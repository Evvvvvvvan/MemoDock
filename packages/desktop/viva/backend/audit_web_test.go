package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// 用页面提取器实际返回的三种编号形式构造相同的两段消息，只比较保存后的可见原文和可用原件。
func TestWindowsWebArchiveOverlapSample(t *testing.T) {
	for _, name := range []string{"stable", "fallback", "upgrade", "downgrade", "renumber", "none"} {
		s := newStoreFixture(t)
		r := NewMemory(s)
		project := t.TempDir()
		syncWindow := func(start, end int) M {
			t.Helper()
			var messages []M
			for i := start; i < end; i++ {
				role := []string{"user", "assistant"}[i%2]
				row := M{"role": role, "content": fmt.Sprintf("Fixture message %d with a distinct detail that persists on scroll.", i)}
				switch {
				case name == "stable" || name == "upgrade" && start != 0 || name == "downgrade" && start == 0:
					row["externalId"] = fmt.Sprintf("id-%d", i)
				case name == "renumber":
					row["externalId"] = fmt.Sprintf("conversation-turn-%d", i-start)
				case name != "none":
					row["externalId"] = "response-" + role
				}
				if start == 0 && (i == 0 || i == 4) {
					row["attachments"] = []M{{"filename": fmt.Sprintf("file-%d.txt", i), "mimeType": "text/plain", "dataUrl": "data:text/plain;base64,YWJj"}}
					if i == 4 {
						row["thinking"] = "evidence"
					}
				}
				messages = append(messages, row)
			}
			v, e := s.Upsert(M{"platform": "chatgpt", "externalId": "archive-" + name, "workspaceCwd": project, "sourceKind": "web_dom", "title": "QA", "messages": messages})
			if e != nil {
				t.Fatal(e)
			}
			conv, e := s.Conversation(str(v["id"]))
			if e != nil {
				t.Fatal(e)
			}
			return conv
		}
		load := func(input M) M {
			t.Helper()
			input["project"] = project
			result, err := r.Relay(t.Context(), input, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		seed := syncWindow(0, 8)
		if integer(seed["messageCount"]) != 8 || integer(seed["attachmentCount"]) != 2 {
			t.Fatal("原始样本不完整")
		}
		old := maps(seed["messages"])
		ref := old[1]
		ref["stamp"] = memoryStamp(ref)
		load(M{"type": "mark", "ref": ref, "kind": "decision", "summary": "approved sample"})
		load(M{"type": "save", "refs": []M{ref}, "goal": "QA"})
		initial := load(M{"type": "read"})
		if integer(initial["invalid"]) != 0 || len(maps(initial["saved"])) != 1 {
			t.Fatal("原始标记失效")
		}
		detail := syncWindow(4, 10)
		current := load(M{"type": "read"})
		bytes, thoughts := 0, 0
		for _, msg := range maps(detail["messages"]) {
			for _, file := range maps(msg["attachments"]) {
				if data, err := os.ReadFile(str(file["localPath"])); err == nil {
					bytes += len(data)
				}
			}
			if str(msg["thinking"]) != "" {
				thoughts++
			}
		}
		refreshed, e := s.Search(M{"q": "Fixture message 0 with a distinct detail"})
		if e != nil {
			t.Fatal(e)
		}
		result := M{"case": name, "messages": integer(detail["messageCount"]), "files": integer(detail["attachmentCount"]), "bytes": bytes, "thoughts": thoughts, "invalid": integer(current["invalid"]), "saved": len(maps(current["saved"])), "firstSearch": integer(refreshed["total"])}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("MD27_WEB %s", data)
	}
}

// 只载入测试目录内的静态页面。用真实浏览器采集消息，再验证Node核心的保存结果。
func TestWindowsArchivePageComparison(t *testing.T) {
	if runtime.GOOS != "windows" {
		return
	}
	root := os.Getenv("GITHUB_WORKSPACE")
	if root == "" {
		t.Skip("仅在隔离的Windows工作区运行")
	}
	edge := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe")
	script := `import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import {spawnSync} from 'node:child_process';
import {pathToFileURL} from 'node:url';
import {buildSync} from 'esbuild';
import {MemoDockStore} from '@memodock/core';
import assert from 'node:assert/strict';

const dir = fs.mkdtempSync(path.join(os.tmpdir(),'archive-browser-'));
const store = new MemoDockStore(path.join(dir,'data'));
try {
  const chrome = process.argv[2];
  const page = path.join(dir,'window.html');
  const code = buildSync({
    entryPoints: ['packages/extension/src/content/adapters/chatgpt.ts'],
    platform: 'browser', format: 'iife', globalName: 'plugin', bundle: true, write: false,
  }).outputFiles[0].text;
  fs.writeFileSync(path.join(dir,'adapter.js'),code);
  fs.writeFileSync(page, "<!DOCTYPE html><html><head><meta charset=\"UTF-8\"></head><body><main></main><script src=\"adapter.js\"></script><script>\n (async()=>{\n const cases={};\n for(const kind of ['stable','fallback','upgrade','downgrade','renumber','none']){\n  const captures=[];\n  for(const round of [0,1]){\n   const host=document.querySelector('main'); host.replaceChildren();\n   const start=round===0?0:4,end=round===0?8:10;\n   for(let i=start;i<end;i++){\n    const role=i%2===0?'user':'assistant',el=document.createElement('div');\n    el.setAttribute('data-message-author-role',role);\n    if(kind!=='none')el.setAttribute('data-testid',kind==='renumber'?'conversation-turn-'+(i-start):'response-'+role);\n    if(kind==='stable'||kind==='upgrade'&&round===1||kind==='downgrade'&&!round)el.setAttribute('data-message-id','id-'+i);\n    const text=document.createElement('div');text.className=role==='assistant'?'markdown':'whitespace-pre-wrap';text.textContent='Fixture message '+i+' with a distinct detail that persists on scroll.';el.append(text);host.append(el);\n   }\n   captures.push(await plugin.chatgptAdapter.extractMessages(document));\n  }\n  cases[kind]=captures\n }\n document.body.textContent='MD27RESULT'+btoa(unescape(encodeURIComponent(JSON.stringify(cases))))+'MD27END'\n })().catch(e=>{document.body.textContent='ERROR'+e.message})</script></body></html>");
  const res = spawnSync(chrome, [
    '--headless', '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
    '--disable-sync', '--user-data-dir='+path.join(dir,'profile'), '--dump-dom', pathToFileURL(page).href,
  ], { timeout: 45000, encoding: 'utf8', stdio: ['ignore','pipe','pipe'] });
  const encoded = res.stdout?.match(/MD27RESULT([A-Za-z0-9+=\/]+)MD27END/);
  if (!encoded) throw Error('No complete page capture, exit '+ res.status);
  const cases = JSON.parse(Buffer.from(encoded[1],'base64').toString('utf8'));
  const report = {};
  for (const [name,[a,b]] of Object.entries(cases)) {
    assert.equal(a.length,8);
    assert.equal(b.length,6);
    assert.deepEqual(a.slice(-4).map(m=>m.content), b.slice(0,4).map(m=>m.content));
    const sync = messages=>store.getConversation(store.upsertConversation({
      platform:'chatgpt',sourceKind:'web_dom',externalId:name,title:'QA',messages,
    }).id);
    for (const i of [0,4]) {
      a[i].attachments=[{filename:'proof-'+i+'.txt',mimeType:'text/plain',dataUrl:'data:text/plain;base64,YWJj'}];
    }
    assert.equal(sync(a).attachmentCount,2);
    const after=sync(b);
    report[name]=[after.messageCount,after.attachmentCount];
  }
  assert.deepEqual(report.stable,[10,2]);
  assert.deepEqual(report.none,[10,2]);
  console.log('MD27_DOM '+JSON.stringify({status:res.status,report}));
} finally {
  store.close();
  fs.rmSync(dir,{recursive:true,force:true,maxRetries:5,retryDelay:300});
}`
	cmd := exec.CommandContext(t.Context(), "node", "--no-warnings", "--input-type=module", "-", edge)
	cmd.Stdin = bytes.NewBufferString(script)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatal(err)
	}
}
