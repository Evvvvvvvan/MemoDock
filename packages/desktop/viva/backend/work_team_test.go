package backend

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkRemoteKnowledge(t *testing.T) {
	client := newService(t.Context(), newStoreFixture(t), "")
	host := newService(t.Context(), newStoreFixture(t), "")
	a, b := t.TempDir(), t.TempDir()
	server := httptest.NewServer(host)
	defer server.Close()
	projectDialog(t, client.Store, a, "private", M{"role": "user", "content": "Atlas private report"})
	if _, err := host.indexDocument(t.Context(), b, "guide.txt", "", "team", []byte("Atlas shared map"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := host.indexDocument(t.Context(), b, "private.txt", "", "private", []byte("Atlas confidential"), false); err != nil {
		t.Fatal(err)
	}
	owner := workAccess{Project: b, Role: "owner", Name: "host"}
	key, err := host.grantAccess(owner, M{"name": "Atlas", "role": "reader"})
	if err != nil {
		t.Fatal(err)
	}
	link := M{"url": server.URL + "/work/", "credential": key["token"]}
	query := M{"query": "Atlas", "team": link}
	hits, e := client.ask(t.Context(), a, query)
	raw := jsonText(hits)
	if e != nil || !strings.Contains(raw, "shared map") || !strings.Contains(raw, "private report") || strings.Contains(raw, "confidential") || strings.Contains(raw, str(key["token"])) {
		t.Fatal("查询结果或授权范围不符", e)
	}
	if e = host.revokeAccess(owner, str(key["id"])); e != nil {
		t.Fatal(e)
	}
	hits, e = client.ask(t.Context(), a, query)
	if e != nil || !truth(hits["teamUnavailable"]) || !strings.Contains(jsonText(hits), "private report") {
		t.Fatal(e)
	}
	for _, addr := range []string{"http://example.invalid", "https://example.invalid/other", "https://hello@example.invalid/work/", "https://example.invalid/work/?x=1"} {
		link["url"] = addr
		if _, e := teamMatches(t.Context(), link, "Atlas"); e == nil {
			t.Fatal("错误地址未拒绝")
		}
	}
}
