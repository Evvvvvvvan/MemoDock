package backend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type workModel struct {
	Name, Repo, Revision, File, Digest string
	Size                               int64
	Port                               int
	Args                               []string
}

var workModels = []workModel{
	{"embed", "Qwen/Qwen3-Embedding-0.6B-GGUF", "370f27d7550e0def9b39c1f16d3fbaa13aa67728", "Qwen3-Embedding-0.6B-Q8_0.gguf", "06507c7b42688469c4e7298b0a1e16deff06caf291cf0a5b278c308249c3e439", 639150592, 43651, []string{"--embedding", "--pooling", "last", "-ub", "4096", "-b", "4096", "-c", "8192"}},
	{"chat", "unsloth/Qwen3-4B-Instruct-2507-GGUF", "a06e946bb6b655725eafa393f4a9745d460374c9", "Qwen3-4B-Instruct-2507-Q4_K_M.gguf", "3605803b982cb64aead44f6c1b2ae36e3acdb41d8e46c8a94c6533bc4c67e597", 2497281120, 43652, []string{"-c", "16384"}},
	{"rerank", "gpustack/bge-reranker-v2-m3-GGUF", "3093af03b1a635e67b084b1d8c03c5f5e020fd05", "bge-reranker-v2-m3-Q8_0.gguf", "a43c7c9b11a4c1517e5bf95151960e1621d1b72f7a493364b01e386cf1aaa1d3", 635676416, 43653, []string{"--rerank", "--pooling", "rank", "-ub", "4096", "-b", "4096", "-c", "8192"}},
}

type modelRun struct {
	phase   string
	failure string
	cancel  context.CancelFunc
	temp    string
}

func llamaBinary() string {
	if program := os.Getenv("MEMODOCK_LLAMA_SERVER"); filepath.IsAbs(program) {
		return program
	}
	program, err := exec.LookPath("llama-server")
	if err == nil && filepath.IsAbs(program) {
		return program
	}
	return ""
}

func (s *service) modelStatus() []M {
	s.work.Lock()
	defer s.work.Unlock()
	out := []M{}
	for _, model := range workModels {
		v := M{"name": model.Name, "file": model.File, "size": model.Size, "port": model.Port, "runtime": llamaBinary() != "", "phase": "idle"}
		v["cached"] = storeFileSize(filepath.Join(s.Dir, "models", model.File)) == model.Size
		if job := s.work.models[model.Name]; job != nil {
			v["phase"], v["error"] = job.phase, job.failure
			if job.temp != "" {
				v["downloaded"] = storeFileSize(job.temp)
			}
		}
		out = append(out, v)
	}
	return out
}

var errWeights = errors.New("模型大小或SHA-256不符，请核对模型文件")
var errModelDownload = errors.New("无法下载模型，请检查网络和磁盘空间")

func checkWeights(data io.Reader, dest io.Writer, model workModel) error {
	digest := sha256.New()
	n, e := io.Copy(io.MultiWriter(dest, digest), io.LimitReader(data, model.Size+1))
	if e != nil {
		return e
	}
	if n != model.Size || hex.EncodeToString(digest.Sum(nil)) != model.Digest {
		return errWeights
	}
	return nil
}

func (s *service) modelFile(ctx context.Context, m workModel, job *modelRun) (string, error) {
	dir := filepath.Join(s.Dir, "models")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	target := filepath.Join(dir, m.File)
	if meta, e := os.Lstat(target); e == nil {
		if !meta.Mode().IsRegular() || meta.Size() != m.Size {
			return "", errWeights
		}
		f, e := os.Open(target)
		if e != nil {
			return "", e
		}
		return target, errors.Join(checkWeights(f, io.Discard, m), f.Close())
	} else if !os.IsNotExist(e) {
		return "", e
	}
	// 下载地址和校验值固定在程序内，不接受来自归档、网页或Agent的模型地址。
	client := http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 6 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" || (host != "huggingface.co" && !strings.HasSuffix(host, ".huggingface.co") && !strings.HasSuffix(host, ".hf.co")) {
			return errModelDownload
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://huggingface.co/"+m.Repo+"/resolve/"+m.Revision+"/"+m.File, nil)
	if e != nil {
		return "", errModelDownload
	}
	response, e := client.Do(req)
	if e != nil {
		return "", errModelDownload
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.ContentLength > 0 && response.ContentLength != m.Size {
		return "", errModelDownload
	}
	f, e := os.CreateTemp(dir, ".download-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	s.work.Lock()
	job.phase, job.temp = "downloading", f.Name()
	s.work.Unlock()
	e = checkWeights(response.Body, f, m)
	if e = errors.Join(e, f.Sync(), f.Close()); e != nil {
		return "", e
	}
	if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return "", errWeights
	}
	return target, os.Rename(f.Name(), target)
}

func (s *service) modelAction(name string, start bool) error {
	var model workModel
	for _, m := range workModels {
		if m.Name == name {
			model = m
			break
		}
	}
	if model.Name == "" {
		return errModel
	}
	s.work.Lock()
	defer s.work.Unlock()
	if s.work.models == nil {
		s.work.models = map[string]*modelRun{}
	}
	if prev := s.work.models[name]; prev != nil && prev.cancel != nil {
		if start {
			return errTaskBusy
		}
		prev.cancel()
		prev.phase = "stopping"
		return nil
	}
	if !start {
		return nil
	}
	bin := llamaBinary()
	if bin == "" {
		return errors.New("请先安装可信的llama-server，或使用已运行的模型服务")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	job := &modelRun{phase: "verifying", cancel: cancel}
	s.work.models[name] = job
	s.work.jobs.Go(func() {
		defer cancel()
		e := s.runModel(ctx, bin, model, job)
		s.work.Lock()
		defer s.work.Unlock()
		job.phase, job.temp, job.cancel = "idle", "", nil
		if ctx.Err() == nil && e != nil {
			job.failure = e.Error()
		}
	})
	return nil
}

func (s *service) runModel(ctx context.Context, bin string, m workModel, job *modelRun) error {
	port := strconv.Itoa(m.Port)
	endpoint := "127.0.0.1:" + port
	listener, e := net.Listen("tcp4", endpoint)
	if e != nil {
		return errors.New("本机端口已被占用，已有模型服务可直接使用")
	}
	listener.Close()
	file, e := s.modelFile(ctx, m, job)
	if e != nil {
		return e
	}
	s.work.Lock()
	job.phase = "starting"
	s.work.Unlock()
	args := []string{"--offline", "--no-webui", "--host", "127.0.0.1", "--port", port, "--alias", "local-" + m.Name, "--parallel", "1", "-m", file}
	cmd := exec.CommandContext(ctx, bin, append(args, m.Args...)...)
	cmd.Dir = filepath.Dir(file)
	if err := cmd.Start(); err != nil {
		return errModel
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return errModel
		case <-tick.C:
			check, cancel := context.WithTimeout(ctx, time.Second)
			req, _ := http.NewRequestWithContext(check, "GET", "http://"+endpoint+"/health", nil)
			resp, e := workModelClient.Do(req)
			if e == nil {
				resp.Body.Close()
			}
			cancel()
			if e == nil && resp.StatusCode == 200 {
				s.work.Lock()
				job.phase = "ready"
				s.work.Unlock()
				<-done
				return errModel
			}
		}
	}
}
