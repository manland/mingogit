package main

import (
	"context"
	"os"
	"time"

	"github.com/go-git/go-billy/v6/memfs"
	"github.com/go-git/go-billy/v6/osfs"
	git "github.com/go-git/go-git/v6"
	branch "github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/cache"
	"github.com/go-git/go-git/v6/plumbing/format/config"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/transport"
	"github.com/go-git/go-git/v6/storage"
	"github.com/go-git/go-git/v6/storage/filesystem"
	"github.com/go-git/go-git/v6/storage/memory"
	"github.com/go-git/go-git/v6/storage/transactional"
)

const REPO_DIR = "/tmp/root"
const BRANCH = "main"

const filepath = "README.md"
const filecontent = "Hello world!"

type gitRootFsLoader struct {
	repo   *git.Repository
	storer *filesystem.Storage
}

func NewGitRootFsLoader(ctx context.Context, repoName string) (*gitRootFsLoader, error) {
	storerCache := cache.NewObjectLRUDefault()
	bfs := filesystem.NewStorage(osfs.New(REPO_DIR, osfs.WithBoundOS()), storerCache)
	repo, err := git.Open(bfs, nil)
	if err != nil {
		return nil, err
	}
	return &gitRootFsLoader{
		repo:   repo,
		storer: bfs,
	}, nil
}

func (fs *gitRootFsLoader) Load(ep *transport.Endpoint) (storage.Storer, error) {
	return fs.storer, nil
}

func (fs *gitRootFsLoader) Close() error {
	return fs.storer.Close()
}

func InitRepo() error {
	repo, err := git.PlainInit(REPO_DIR, true, git.WithDefaultBranch(plumbing.NewBranchReferenceName(BRANCH)), git.WithObjectFormat(config.SHA1))
	if err != nil {
		return err
	}
	if err := repo.CreateBranch(&branch.Branch{
		Name:  BRANCH,
		Merge: plumbing.NewBranchReferenceName(BRANCH),
	}); err != nil {
		return err
	}

	storer := transactional.NewStorage(repo.Storer, memory.NewStorage())

	repoWrite, err := git.Open(storer, memfs.New())
	if err != nil {
		return err
	}

	worktree, err := repoWrite.Worktree()
	if err != nil {
		return err
	}

	f, err := worktree.Filesystem.OpenFile(filepath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0666)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(filecontent))
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	err = worktree.AddWithOptions(&git.AddOptions{All: true})
	if err != nil {
		return err
	}

	_, err = worktree.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "me", Email: "me@test.com", When: time.Now()},
	})
	if err != nil {
		return err
	}

	storer.Commit()
	return nil
}
