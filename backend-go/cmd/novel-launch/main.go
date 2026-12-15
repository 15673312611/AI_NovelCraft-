package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const state = ".novel/current"
const socket = ".novel/launch.sock"

var digest = regexp.MustCompile("^[0-9a-f]{64}$")

type child struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *child) stop() {
	if p != nil {
		_ = p.cmd.Process.Signal(syscall.SIGTERM)
	}
}
func (p *child) alive() bool {
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}
func check(id string) error {
	if !digest.MatchString(id) {
		return errors.New("invalid version")
	}
	f, e := os.Open(".novel/" + id)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return e
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != id {
		return errors.New("checksum failed")
	}
	return nil
}

func start(ctx context.Context, listener *os.File, id string) (*child, error) {
	if e := check(id); e != nil {
		return nil, e
	}
	r, w, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	defer r.Close()
	defer w.Close()
	cmd := exec.Command(".novel/" + id)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{listener, w}
	cmd.Env = append(os.Environ(), "NOVEL_LISTEN_FD=3", "NOVEL_READY_FD=4", "SERVER_PORT=8080")
	gate, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	defer gate.Close()
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	w.Close()
	p := &child{cmd, make(chan struct{})}
	go func() { err := cmd.Wait(); log.Printf("backend %s exit: %v", id[:12], err); close(p.done) }()
	ready := make(chan bool, 1)
	go func() { var b [1]byte; _, err := io.ReadFull(r, b[:]); ready <- err == nil && b[0] == 'R' }()
	select {
	case ok := <-ready:
		if ok && ctx.Err() == nil {
			if _, err := gate.Write([]byte("G")); err == nil {
				select {
				case <-time.After(time.Second):
					return p, nil
				case <-p.done:
				}
			}
		}
	case <-time.After(90 * time.Second):
	case <-ctx.Done():
	}
	_ = cmd.Process.Kill()
	<-p.done
	return nil, errors.New("startup failed, see Baota logs")
}

func save(id, prev string) error {
	if err := os.WriteFile(state+".tmp", []byte(id+" "+prev+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(state+".tmp", state)
}

func run() error {
	if _, e := os.Stat(".env"); e != nil {
		return e
	}
	data, e := os.ReadFile(state)
	if e != nil {
		return e
	}
	ids := strings.Fields(string(data))
	if len(ids) < 1 || len(ids) > 2 {
		return errors.New("invalid state")
	}
	for _, v := range ids {
		if !digest.MatchString(v) {
			return errors.New("bad version")
		}
	}
	current, previous := ids[0], ""
	if len(ids) == 2 {
		previous = ids[1]
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	ln, e := net.Listen("tcp", ":8080")
	if e != nil {
		return e
	}
	file, e := ln.(*net.TCPListener).File()
	ln.Close()
	if e != nil {
		return e
	}
	defer file.Close()
	os.Remove(socket)
	control, e := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if e != nil {
		return e
	}
	defer control.Close()
	if e = os.Chmod(socket, 0660); e != nil {
		return e
	}
	active, e := start(ctx, file, current)
	var draining *child
	defer func() {
		active.stop()
		draining.stop()
		if active != nil {
			<-active.done
		}
		if draining != nil {
			<-draining.done
		}
	}()
	for ctx.Err() == nil {
		if !active.alive() {
			if previous == "" {
				return fmt.Errorf("backend unavailable: %v", e)
			}
			log.Print("restoring previous version")
			active, e = start(ctx, file, previous)
			if e != nil {
				return e
			}
			current, previous = previous, ""
			if e = save(current, previous); e != nil {
				return e
			}
		}
		control.SetDeadline(time.Now().Add(time.Second))
		c, err := control.AcceptUnix()
		if err != nil {
			if t, ok := err.(net.Error); ok && t.Timeout() {
				continue
			}
			return err
		}
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		line, err := bufio.NewReader(io.LimitReader(c, 100)).ReadString('\n')
		id := strings.TrimSpace(line)
		if id == "rollback" {
			id = previous
		}
		switch {
		case err != nil || !digest.MatchString(id):
			fmt.Fprintln(c, "ERROR invalid or missing release")
		case id == current:
			fmt.Fprintln(c, "OK unchanged")
		case draining.alive():
			fmt.Fprintln(c, "ERROR old tasks still running, retry later")
		default:
			next, err := start(ctx, file, id)
			if err == nil {
				if err = save(id, current); err == nil {
					expired := previous
					previous, current = current, id
					draining, active = active, next
					draining.stop()
					if expired != "" && expired != id && expired != previous {
						os.Remove(".novel/" + expired)
					}
				} else {
					next.stop()
					draining = next
				}
			}
			if err != nil {
				fmt.Fprintln(c, "ERROR", err)
			} else {
				fmt.Fprintln(c, "OK", id[:12])
			}
		}
		c.Close()
	}
	return nil
}

func main() {
	exe, e := os.Executable()
	if e != nil {
		log.Fatal(e)
	}
	if e = os.Chdir(filepath.Dir(filepath.Dir(exe))); e != nil {
		log.Fatal(e)
	}
	if len(os.Args) == 3 && os.Args[1] == "switch" {
		conn, err := net.DialTimeout("unix", socket, 3*time.Second)
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(105 * time.Second))
		fmt.Fprintln(conn, os.Args[2])
		msg, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			log.Fatal(err)
		}
		if !strings.HasPrefix(msg, "OK ") {
			log.Fatal(msg)
		}
		fmt.Print(msg)
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
