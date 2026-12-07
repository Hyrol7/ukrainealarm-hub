package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Hyrol7/ukrainealarm-hub/internal/dbtest"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "alerthub-bin")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "alerthub")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func freePort(t testing.TB) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func waitFor(t testing.TB, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

// fakeUA — мінімальний API ukrainealarm: область 3 → район 3100 → громада 3101.
type fakeUA struct {
	mu     sync.Mutex
	idx    int
	alerts string
	calls  int
	hooks  []string // "МЕТОД адреса" запитів /api/v3/webhook
}

func (f *fakeUA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "test-token" {
		http.Error(w, "unauthorized", 401)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	switch r.URL.Path {
	case "/api/v3/regions":
		io.WriteString(w, `{"states":[{"regionId":"3","regionName":"Область 3","regionType":"State","regionChildIds":[
			{"regionId":"3100","regionName":"Район 3-1","regionType":"District","regionChildIds":[
				{"regionId":"3101","regionName":"Громада 3-1-1","regionType":"Community"}]}]}]}`)
	case "/api/v3/alerts/status":
		fmt.Fprintf(w, `{"lastActionIndex":%d}`, f.idx)
	case "/api/v3/alerts":
		io.WriteString(w, f.alerts)
	case "/api/v3/webhook":
		var b struct {
			URL string `json:"webHookUrl"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		f.hooks = append(f.hooks, r.Method+" "+b.URL)
		io.WriteString(w, `{"ok":true}`)
	default:
		http.NotFound(w, r)
	}
}

func certFile(t testing.TB, k *rsa.PrivateKey) string {
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "webhook"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func signed(k *rsa.PrivateKey, body []byte) http.Header {
	ts := time.Now().Unix()
	h := sha256.Sum256(append([]byte(strconv.FormatInt(ts, 10)+"."), body...))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, h[:])
	hd := http.Header{}
	hd.Set("Content-Type", "application/json")
	hd.Set("X-Webhook-Signature", base64.StdEncoding.EncodeToString(sig))
	hd.Set("X-Webhook-Timestamp", strconv.FormatInt(ts, 10))
	hd.Set("X-Webhook-Key-Id", "test")
	hd.Set("X-Webhook-Signature-Alg", "rsa-sha256")
	return hd
}

type resp struct {
	code int
	body string
}

func get(t testing.TB, url, token string) resp {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return resp{code: -1, body: err.Error()}
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return resp{r.StatusCode, string(b)}
}

func post(t testing.TB, url string, body []byte, hd http.Header) int {
	t.Helper()
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	for k, v := range hd {
		req.Header[k] = v
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

type regionState struct {
	State string `json:"state"`
	Level string `json:"level"`
}

func status(t testing.TB, pub, token, region string) regionState {
	t.Helper()
	r := get(t, "http://"+pub+"/api/v1/status?regions="+region, token)
	var s struct {
		Regions map[string]regionState `json:"regions"`
	}
	if r.code != 200 || json.Unmarshal([]byte(r.body), &s) != nil {
		t.Fatalf("status: %d %s", r.code, r.body)
	}
	return s.Regions[region]
}

var tokenRe = regexp.MustCompile(`ac_[A-Za-z0-9_-]{43}`)

// Одна служба: збирач (API + webhook) і роздача в одному процесі й одній БД.
func TestHubEndToEnd(t *testing.T) {
	ua := &fakeUA{idx: 1, alerts: `[{"regionId":"3","regionType":"State","activeAlerts":[
		{"regionId":"3","regionType":"State","type":"AIR","activeAlertLevels":[{"alertLevel":"Red","reason":"Missile","createdAt":"` +
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339) + `"}]}]}]`}
	hs := httptest.NewServer(ua)
	defer hs.Close()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	dir := t.TempDir()
	dsn := dbtest.DSN(t, filepath.Join(dir, "hub.db"))
	hook, pub, loc := freePort(t), freePort(t), freePort(t)
	secret := "test-hook-secret-0123456789abcdef"
	env := append(os.Environ(), "ENV_FILE=/nonexistent", "ALERTD_URL=",
		"UA_TOKEN=test-token", "UA_API_BASE="+hs.URL, "HOOK_SECRET="+secret, "HOOK_LISTEN="+hook,
		"PUBKEY_FILE="+certFile(t, key), "POLL_INTERVAL=1s", "API_MIN_GAP=0s",
		"DB_DSN="+dsn, "ADMIN_SOCKET="+filepath.Join(dir, "admin.sock"),
		"LOCAL_LISTEN="+loc, "PUBLIC_LISTEN="+pub, "PUBLIC_IP_SOURCE=remote", "ADMIN_LISTEN=off",
		"PUBLIC_URL=http://"+pub)
	cli := func(args ...string) (string, error) {
		c := exec.Command(bin, args...)
		c.Env = env
		out, err := c.CombinedOutput()
		return string(out), err
	}

	var log bytes.Buffer
	cmd := exec.Command(bin, "run")
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	defer func() {
		if !stopped {
			cmd.Process.Kill()
			cmd.Wait()
			t.Logf("log:\n%s", log.String())
		}
	}()
	waitFor(t, "healthy", func() bool {
		r := get(t, "http://"+loc+"/health", "")
		return r.code == 200
	})
	if r := get(t, "http://"+loc+"/collector/health", ""); r.code != 200 {
		t.Fatalf("collector health: %d %s", r.code, r.body)
	}

	out, err := cli("token", "add", "--name", "лампа", "--regions", "3101", "--rpm", "600")
	tok := tokenRe.FindString(out)
	if err != nil || tok == "" {
		t.Fatalf("token add: %v\n%s", err, out)
	}
	// стан з API: тривога області видна в громаді
	waitFor(t, "poll red", func() bool { s := status(t, pub, tok, "3101"); return s.State == "active" && s.Level == "red" })

	// unsigned webhook відкидається, підписаний — приймається й знімає тривогу
	body := []byte(`{"status":"Deactivate","regionId":"3","alarmType":"AIR","createdAt":"` + time.Now().UTC().Format(time.RFC3339) + `","activeAlertLevels":[]}`)
	if c := post(t, "http://"+hook+"/hook/"+secret, body, http.Header{"Content-Type": {"application/json"}}); c != 401 {
		t.Fatalf("unsigned webhook: %d", c)
	}
	ua.mu.Lock()
	ua.idx, ua.alerts = 2, `[]`
	ua.mu.Unlock()
	if c := post(t, "http://"+hook+"/hook/"+secret, body, signed(key, body)); c/100 != 2 {
		t.Fatalf("signed webhook: %d\n%s", c, log.String())
	}
	waitFor(t, "cleared", func() bool { return status(t, pub, tok, "3101").State != "active" })

	if out, err := cli("check"); !strings.Contains(out, "== збирач") || !strings.Contains(out, "== роздача") {
		t.Fatalf("check: %v\n%s", err, out)
	}

	// subscribe/update/unsubscribe ідуть через службу, у її черзі запитів до API
	hookURL := "https://hook.example.com/hook/" + secret
	env = append(env, "PUBLIC_HOOK_URL="+hookURL)
	if out, err := cli("update"); err != nil || !strings.Contains(out, "через службу") || !strings.Contains(out, "update: OK") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	ua.mu.Lock()
	hooks := append([]string(nil), ua.hooks...)
	ua.mu.Unlock()
	if len(hooks) != 1 || hooks[0] != "PATCH "+hookURL {
		t.Fatalf("webhook requests: %q", hooks)
	}
	// адреса з іншим секретом, ніж у запущеної служби: служба відмовляє й просить перезапуск
	other := append(append([]string(nil), env...), "HOOK_SECRET=other-secret-0123456789abcdef0", "PUBLIC_HOOK_URL=https://hook.example.com/hook/other-secret-0123456789abcdef0")
	c := exec.Command(bin, "update")
	c.Env = other
	if out, err := c.CombinedOutput(); err == nil || !strings.Contains(string(out), "перезапустіть") {
		t.Fatalf("update with foreign secret: %v\n%s", err, out)
	}

	cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		stopped = true
		if err != nil {
			t.Fatalf("exit: %v\n%s", err, log.String())
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("no graceful stop\n%s", log.String())
	}

	// одна БД: таблиці збирача й роздачі поруч
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tbl := range []string{"tokens", "events"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?`, tbl).Scan(&n); err != nil || n != 1 {
			t.Fatalf("table %s: %d %v", tbl, n, err)
		}
	}
}
