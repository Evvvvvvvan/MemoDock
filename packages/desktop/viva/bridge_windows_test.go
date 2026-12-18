package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestWindowsFileActions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	driver, err := app.NewDriver(app.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	dir := t.TempDir()
	doc := filepath.Join(dir, "项目记录.md")
	script := filepath.Join(dir, "项目记录.md.CMD")
	for _, path := range []string{doc, script} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !openPath(doc, false) || !openPath(script, false) {
		t.Fatal("文档或附件操作失败")
	}
	opened, _ := driver.LastOpenedPath()
	revealed, _ := driver.LastRevealedPath()
	if opened != doc || revealed != script || openPath("file:///C:/notes.md", true) || openPath("notes.md", false) {
		t.Fatalf("只应打开文档，脚本仅定位到资源管理器 %q %q", opened, revealed)
	}
	if err := driver.QueueSaveFile(doc, nil); err != nil {
		t.Fatal(err)
	}
	if panel(2, filepath.Base(doc)) != doc {
		t.Fatal("保存位置丢失")
	}
	if opt, ok := driver.LastSaveFileRequest(); !ok || opt.SuggestedName != filepath.Base(doc) || opt.DefaultExtension != "md" {
		t.Fatalf("文件名或后缀异常 %+v", opt)
	}
	if err := driver.QueueOpenFiles(nil, app.ErrCanceled); err != nil {
		t.Fatal(err)
	}
	if panel(0, "选择文件") != "" {
		t.Fatal("取消选择后仍然返回文件")
	}
}

func TestWindowsImagePreview(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{R: 255, A: 128}), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "预览.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	pic := photo(path, 4)
	if pic.Width != 4 || pic.Height != 2 || pic.Stride != 16 || !bytes.Equal(pic.Pix[:4], []byte{0, 0, 128, 128}) {
		t.Fatalf("预览比例或透明度异常 %+v", pic)
	}
}
