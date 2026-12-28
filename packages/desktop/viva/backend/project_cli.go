package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const projectUsage = "MemoDock --project <absolute-directory|.> context | prompt | hook | changes <cursor> | source <id> | search <text> | propose | export | import | stdio | work-stdio | ask <question> | upload <file>... | gaps | extract | serve [options] | pi [args...] | omp [args...]"

// 本地命令和项目MCP共用校验与查询逻辑。启动钩子必须同时匹配客户端报告的目录。
func ProjectCLI(dir, exe string, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 1 && args[0] == "--help" {
		_, err := fmt.Fprintln(out, projectUsage)
		return err
	}
	if len(args) < 2 {
		return errors.New(projectUsage)
	}
	project, op := args[0], args[1]
	if project == "." {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		home, err := os.UserHomeDir()
		if err != nil || cwd == filepath.Clean(home) || cwd == filepath.Clean(dir) {
			return errContextProject
		}
		project = cwd
	}
	if !contextProject(project) {
		return errContextProject
	}
	var tool string
	input := M{}
	switch {
	case op == "serve":
		return ServeProject(dir, project, args[2:], out)
	case op == "work-stdio" && len(args) == 2:
		return serveStdio(dir, exe, project, in, out, true)
	case op == "ask" && len(args) == 3, op == "upload" && len(args) >= 3, (op == "gaps" || op == "extract") && len(args) == 2:
		return workspaceCLI(dir, project, args[1:], out)
	case op == "pi" || op == "omp":
		if args[0] != "." {
			return errContextProject
		}
		return launchProjectAgent(dir, project, op, args[2:], in, out)
	case len(args) == 2:
		switch op {
		case "stdio":
			return runStdio(dir, exe, project, in, out)
		case "propose", "hook":
			raw, err := io.ReadAll(io.LimitReader(in, (1<<20)+1))
			if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &input) != nil || input == nil {
				return errors.New("需要单个JSON对象")
			}
			if op == "hook" {
				if input["cwd"] != project || input["hook_event_name"] != "SessionStart" {
					return errContextProject
				}
			} else {
				tool = "propose_project_memory"
			}
		case "prompt", "context", "export", "import":
		default:
			return errors.New(projectUsage)
		}
	case len(args) == 3 && op == "changes":
		tool, input["cursor"] = "get_project_changes", args[2]
	case len(args) == 3 && op == "source":
		tool, input["id"] = "get_project_source", args[2]
	case len(args) == 3 && op == "search":
		tool, input["query"] = "search_project_evidence", args[2]
	default:
		return errors.New(projectUsage)
	}

	var s *Store
	var err error
	if op == "import" || op == "propose" {
		s, err = OpenStore(dir)
	} else {
		s, err = OpenSnapshot(dir)
	}
	if err != nil {
		return err
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	memory := NewMemory(s)
	var data any
	switch op {
	case "context", "prompt", "hook":
		snapshot, e := memory.ProjectContext(ctx, project, "")
		if e != nil {
			return e
		}
		data = snapshot
		if op == "prompt" {
			_, err = io.WriteString(out, snapshot.Prompt())
			return err
		}
		if op == "hook" {
			data = M{"hookSpecificOutput": M{"hookEventName": "SessionStart", "additionalContext": snapshot.Prompt()}}
		}
	case "export":
		data, err = memory.ExportContext(ctx, project)
	case "import":
		raw, e := io.ReadAll(io.LimitReader(in, exchangeLimit+1))
		if e != nil {
			return e
		}
		data, err = memory.ImportContext(project, raw)
	default:
		data, err = memory.projectTool(ctx, project, tool, input)
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(data)
}

// 客户端只接收临时文件名，命令行参数中不放记忆正文。启动前释放数据库快照。
func launchProjectAgent(dir, project, agent string, args []string, in io.Reader, out io.Writer) error {
	s, err := OpenSnapshot(dir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	b, err := NewMemory(s).ProjectContext(ctx, project, "")
	cancel()
	if err = errors.Join(err, s.Close()); err != nil {
		return err
	}
	if prompt := b.Prompt(); prompt != "" {
		f, err := os.CreateTemp("", "memodock-context-*.md")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = io.WriteString(f, prompt)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		args = append([]string{"--append-system-prompt", f.Name()}, args...)
	}
	cmd := exec.Command(agent, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = project, in, out, os.Stderr
	return cmd.Run()
}
