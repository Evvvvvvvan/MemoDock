package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// 命令行沿用工作台的项目边界，按文件输出结果，前面成功的文档在重试时直接去重。
func workspaceCLI(dir, project string, args []string, out io.Writer) error {
	db, err := OpenStore(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	folders, err := loadProjectFolders(db)
	if err != nil {
		return err
	}
	project = folders.root(project)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	s := newService(ctx, db, "")
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	switch args[0] {
	case "ask":
		input := M{"query": args[1]}
		start := time.Now()
		answer, e := s.ask(ctx, project, input)
		if e != nil {
			return e
		}
		err = enc.Encode(answer)
		s.projectReceipt(project, "cli", "context_search", input, answer, start, nil)(err == nil)
		return err
	case "gaps":
		rows, e := s.gaps(project, "open", 0)
		if e != nil {
			return e
		}
		return enc.Encode(rows)
	case "extract":
		result, e := s.extractOnce(ctx, project, false)
		if e != nil {
			return e
		}
		return enc.Encode(result)
	case "upload":
		for _, name := range args[1:] {
			body, e := readWorkFile(name)
			if e != nil {
				return fmt.Errorf("%s: %w", filepath.Base(name), e)
			}
			result, e := s.indexDocument(ctx, project, filepath.Base(name), "", "MemoDock", body, false)
			if e != nil {
				return fmt.Errorf("%s: %w", filepath.Base(name), e)
			}
			if e = enc.Encode(result); e != nil {
				return e
			}
		}
		return nil
	}
	return errors.New(projectUsage)
}

func readWorkFile(name string) ([]byte, error) {
	info, e := os.Lstat(name)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > knowledgeLimit {
		return nil, errDocument
	}
	f, e := os.Open(name)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, knowledgeLimit+1))
}
