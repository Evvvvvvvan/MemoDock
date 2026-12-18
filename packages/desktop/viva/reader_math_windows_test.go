package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsMathJSRT(t *testing.T) {
	assets := mathTestAssets()
	// 非法JSON会使脚本抛出异常，下一批仍应正常排版。
	if got := mathLayout(assets, []byte("[")); got != nil {
		t.Fatal("脚本异常时不应生成排版结果")
	}
	values := []string{`\text{甲😀乙");throw 7;//}`, `\badcommand`, strings.Repeat("a", 2049), `\sqrt{x^2}`}
	results := layoutExpressions(assets, values)
	if len(results) != len(values) {
		t.Fatal("系统Chakra未能加载发行包中的KaTeX并返回完整结果")
	}
	if !strings.Contains(results[0], "甲😀乙") || !strings.Contains(results[0], "throw 7;") ||
		results[1] != "" || results[2] != "" || !strings.Contains(results[3], "<msqrt>") || !strings.Contains(results[3], "<msup>") {
		t.Fatalf("UTF-16、异常隔离或MathML输出错误 %q", results)
	}
}

func TestWindowsMathUntrustedScript(t *testing.T) {
	assets := t.TempDir()
	raw := `$x^2$`
	matches := readerEquations(raw)
	check := func() {
		t.Helper()
		results := layoutExpressions(assets, []string{matches[0].source})
		if len(results) != 0 || renderReaderMath(raw, matches, results) != raw {
			t.Fatal("缺少可信脚本时应保留原始公式")
		}
	}
	check()
	script := `var katex = {renderToString: function() {return '<math>changed</math>';}};`
	if err := os.WriteFile(filepath.Join(assets, "katex.min.js"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	check()
}
