package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/anmitsu/go-shlex"
	gitbackend "github.com/go-git/go-git/v6/backend/git"
	"github.com/go-git/go-git/v6/plumbing/protocol/packp"
	"golang.org/x/crypto/ssh"
)

const (
	SSH_EXTENSIONS_KEY_PUBKEY_FP = "pubkey-fp"
)

type sshServer struct {
	keys map[string]ssh.PublicKey
}

func NewServerSsh() *sshServer {
	return &sshServer{
		keys: make(map[string]ssh.PublicKey),
	}
}

func (srv *sshServer) ListenAndServe() error {
	config := &ssh.ServerConfig{
		NoClientAuth: false,
		PublicKeyCallback: func(c ssh.ConnMetadata, pubKey ssh.PublicKey) (*ssh.Permissions, error) {
			sha256fp := ssh.FingerprintSHA256(pubKey)
			srv.keys[sha256fp] = pubKey
			return &ssh.Permissions{
				// Record the public key used for authentication.
				Extensions: map[string]string{
					SSH_EXTENSIONS_KEY_PUBKEY_FP: sha256fp,
				},
			}, nil
		},
	}

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	sshSigner, err := ssh.NewSignerFromSigner(privateKey)
	if err != nil {
		return err
	}

	config.AddHostKey(sshSigner)

	lis, err := net.Listen("tcp", "0.0.0.0:4545")
	if err != nil {
		return err
	}
	defer lis.Close()
	for {
		conn, err := lis.Accept()
		if err != nil {
			return err
		}

		go func(conn net.Conn) {
			defer conn.Close()

			sshConn, newChanChan, newReq, err := ssh.NewServerConn(conn, config)
			if err != nil {
				fmt.Println("error when creating server conn", err)
				return
			}
			defer sshConn.Close()
			go ssh.DiscardRequests(newReq)
			for newChan := range newChanChan {
				if newChan.ChannelType() == "session" {
					ch, reqc, err := newChan.Accept()
					if err != nil {
						fmt.Println("error when accepting session", err)
						return
					}
					srv.newSession(ch, reqc, sshConn.Conn.User(), sshConn.Permissions.Extensions[SSH_EXTENSIONS_KEY_PUBKEY_FP]).handle()
				} else {
					fmt.Println("unknown channel type", errors.New("channel unknown"))
				}
			}
		}(conn)
	}
}

type sshSession struct {
	srv  *sshServer
	ch   ssh.Channel
	reqc <-chan *ssh.Request
	ctx  context.Context
}

func (srv *sshServer) newSession(ch ssh.Channel, reqc <-chan *ssh.Request, pseudo string, sshKeyFp string) *sshSession {
	return &sshSession{
		srv:  srv,
		ch:   ch,
		reqc: reqc,
		ctx:  context.Background(),
	}
}

func (session *sshSession) handle() {
	for req := range session.reqc {
		switch req.Type {
		case "env":
			//TODO check what is env
			payload := struct{ Key, Value string }{}
			ssh.Unmarshal(req.Payload, &payload)
			req.Reply(true, nil)
		case "exec":
			payload := struct{ Value string }{}
			ssh.Unmarshal(req.Payload, &payload)
			args, err := shlex.Split(payload.Value, true)
			if err != nil {
				return
			}

			cmd := args[0]
			repoName := strings.TrimPrefix(args[1], "/")
			if repoName == "" {
				repoName = "root"
			}

			ld, err := NewGitRootFsLoader(session.ctx, repoName)
			if err != nil {
				fmt.Println("open repo", err)
			}
			defer ld.Close()

			backend := gitbackend.NewBackend(ld)
			backend.ReceivePack = true

			gitReq := packp.GitProtoRequest{
				RequestCommand: cmd,
				Pathname:       "",
				ExtraParams:    []string{"version=1"},
			}

			backend.ServeTCP(session.ctx, &ReadWriteNopCloser{source: session.ch}, &gitReq)
			if err := req.Reply(true, nil); err != nil {
				fmt.Println("req reply error receive pack", err)
			}
			b := ssh.Marshal(struct{ Value uint32 }{0})
			session.ch.SendRequest("exit-status", false, b)
			session.ch.CloseWrite()
			session.ch.Close()
		case "auth-agent-req@openssh.com":
			if req.WantReply {
				req.Reply(true, nil)
			}
		default:
			fmt.Println("type unknown")
		}
	}
}

type ReadWriteNopCloser struct {
	source io.ReadWriteCloser
}

func (s *ReadWriteNopCloser) Read(p []byte) (n int, err error) {
	return s.source.Read(p)
}

func (s *ReadWriteNopCloser) Write(p []byte) (n int, err error) {
	return s.source.Write(p)
}

func (s *ReadWriteNopCloser) Close() error {
	return nil
}
