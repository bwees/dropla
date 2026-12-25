package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/repositories"
	"app/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/skudra-go/ant"
)

const (
	password = "correcthorse"
	content  = "hello"
	index    = "<html>dropla</html>"
)

type instance struct {
	*gussettest.App
	t     *testing.T
	owner *gussettest.Client
}

// start runs the application with an administrator who is signed in.
func start(t *testing.T, change ...func(c *config.Config)) instance {
	t.Helper()
	a := gussettest.New(t, New, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		c.DatabaseDir, c.UploadDir = t.TempDir(), t.TempDir()
		for _, fn := range change {
			fn(c)
		}
	}})
	owner := a.Visitor()
	owner.Post[dtos.UserDto]("/auth/setup", dtos.CreateUserDto{Username: "ann", Password: password})
	return instance{App: a, t: t, owner: owner}
}

func (i instance) send(client *gussettest.Client, method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for n := 0; n < len(header); n += 2 {
		r.Header.Set(header[n], header[n+1])
	}
	return client.Send(r)
}

func (i instance) signIn(username, password string) *gussettest.Client {
	i.t.Helper()
	browser := i.Visitor()
	browser.Post[dtos.UserDto]("/auth/login", dtos.LoginDto{Username: username, Password: password})
	return browser
}

func (i instance) box() dtos.ShareDto {
	return i.owner.Post[dtos.ShareDto]("/shares/", dtos.CreateShareDto{Title: "Bids", Mode: models.ShareModeUploadBox})
}

func (i instance) token() dtos.AccessTokenCreatedDto {
	return i.owner.Post[dtos.AccessTokenCreatedDto]("/tokens/", dtos.CreateAccessTokenDto{Name: "cli"})
}

func (i instance) upload(name, body string) dtos.CliUploadResultDto {
	i.t.Helper()
	token := i.token().Token
	w := i.send(i.Visitor(), "PUT", "/api/cli/upload?name="+name, body, "Authorization", "Bearer "+token)
	if w.Code != http.StatusCreated {
		i.t.Fatalf("upload answers %d %s", w.Code, w.Body)
	}
	var out dtos.CliUploadResultDto
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		i.t.Fatal(err)
	}
	return out
}

func TestAFileFromTheShellReachesAVisitor(t *testing.T) {
	a := start(t)
	uploaded := a.upload("a.html", content)
	share := a.owner.Get[[]dtos.ShareDto]("/shares/", nil)[0]
	visitor := a.Visitor()

	if w := a.send(visitor, "GET", share.Files[0].DownloadPath, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the path of the owner answers %d to a visitor", w.Code)
	}

	w := a.send(visitor, "GET", share.Path+"/f/"+uploaded.FileID, "", "Range", "bytes=1-2")
	if w.Code != http.StatusPartialContent || w.Body.String() != content[1:3] {
		t.Errorf("a range answers %d %q", w.Code, w.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":                 "application/octet-stream",
		"Cross-Origin-Resource-Policy": "cross-origin",
	} {
		if got := w.Header().Get(header); got != want {
			t.Errorf("%s is %q, want %q", header, got, want)
		}
	}

	zip := a.send(visitor, "GET", share.Path+"/all.zip", "")
	if zip.Header().Get("Content-Length") != strconv.Itoa(zip.Body.Len()) {
		t.Errorf("the zip has %d bytes and announces %s", zip.Body.Len(), zip.Header().Get("Content-Length"))
	}
}

func TestATokenOfTheCommandLineIsNotASession(t *testing.T) {
	a := start(t)
	a.Visitor().With("Authorization", "Bearer "+a.token().Token).Fails("unauthorized", "GET", "/shares/", nil)
}

func TestOnlyAnAdministratorSeesUsers(t *testing.T) {
	a := start(t)
	a.owner.Post[dtos.UserDto]("/users/", dtos.CreateUserDto{Username: "bob", Password: password})
	bob := a.signIn("bob", password)
	bob.Fails("permission_missing", "GET", "/users/", nil)
	bob.Post[gusset.None]("/auth/logout", nil)
	bob.Fails("unauthorized", "GET", "/auth/me", nil)
}

// begin starts an upload in parts, and returns its address.
func (i instance) begin(client *gussettest.Client, query string, size int) *httptest.ResponseRecorder {
	return i.send(client, "POST", "/api/uploads?"+query, "", "Tus-Resumable", "1.0.0", "Upload-Length", strconv.Itoa(size))
}

func (i instance) part(client *gussettest.Client, address string, offset int, bytes string) int {
	return i.send(client, "PATCH", address, bytes, "Tus-Resumable", "1.0.0",
		"Upload-Offset", strconv.Itoa(offset), "Content-Type", "application/offset+octet-stream").Code
}

func TestAnUploadContinuesAfterARestart(t *testing.T) {
	database, blobs := t.TempDir(), t.TempDir()
	keep := func(c *config.Config) { c.DatabaseDir, c.UploadDir = database, blobs }
	const half = len(content) / 2
	var address string

	t.Run("first process", func(t *testing.T) {
		a := start(t, keep)
		// A kill can leave the reservation of a request that cannot continue.
		interrupted := models.PendingUpload{ID: "cli", OwnerID: a.owner.Get[dtos.UserDto]("/auth/me", nil).ID, DeclaredSize: 1}
		if err := a.Get[*services.SharesService]().Reserve(&interrupted); err != nil {
			t.Fatal(err)
		}
		address = a.begin(a.owner, "name=a.txt&type=text/plain&title=Plans&session=s1", len(content)).Header().Get("Location")
		if got := a.part(a.owner, address, 0, content[:half]); got != http.StatusNoContent {
			t.Fatalf("the first part answers %d", got)
		}
		a.owner.Fails("share_not_found", "GET", "/upload-sessions/s1/share", nil)
	})

	a := instance{App: gussettest.New(t, New, gussettest.Options[config.Config]{Config: keep}), t: t}
	a.owner = a.signIn("ann", password)
	owner := a.owner.Get[dtos.UserDto]("/auth/me", nil).ID
	if used, err := a.Get[*repositories.SharesRepository]().OwnerUsage(owner); err != nil || used != int64(len(content)) {
		t.Errorf("after the restart, %d bytes are reserved, %v", used, err)
	}
	if got := a.part(a.owner, address, half, content[half:]); got != http.StatusNoContent {
		t.Fatalf("the last part answers %d", got)
	}
	share := a.owner.Get[dtos.ShareDto]("/upload-sessions/s1/share", nil)
	if share.Title != "Plans" || len(share.Files) != 1 || share.Files[0].Name != "a.txt" || share.Files[0].ContentType != "text/plain" {
		t.Fatalf("the upload made the share %+v", share)
	}
	if w := a.owner.Root().Do("GET", share.Files[0].DownloadPath, nil); w.Body.String() != content {
		t.Errorf("the file has the content %q", w.Body)
	}
}

func TestWhoCanStartAnUpload(t *testing.T) {
	a := start(t, func(c *config.Config) { c.MaxUploadBytes = 10 })
	secret := "open sesame"
	locked := a.owner.Post[dtos.ShareDto]("/shares/", dtos.CreateShareDto{Mode: models.ShareModeUploadBox, Password: &secret})
	send := a.owner.Post[dtos.ShareDto]("/shares/", dtos.CreateShareDto{Mode: models.ShareModeSend})
	guest := a.Visitor()
	guest.Post[dtos.PublicShareDto]("/s/"+token(locked)+"/unlock", dtos.UnlockDto{Password: secret})

	for name, c := range map[string]struct {
		client *gussettest.Client
		query  string
		size   int
		want   int
	}{
		"a visitor without a link":        {a.Visitor(), "", 5, http.StatusUnauthorized},
		"a visitor of a send share":       {a.Visitor(), "&share=" + token(send), 5, http.StatusForbidden},
		"the owner of a send share":       {a.owner, "&share=" + token(send), 5, http.StatusCreated},
		"a visitor without the password":  {a.Visitor(), "&share=" + token(locked), 5, http.StatusUnauthorized},
		"a visitor with the password":     {guest, "&share=" + token(locked), 5, http.StatusCreated},
		"a file that is larger than ever": {a.owner, "", 11, http.StatusRequestEntityTooLarge},
	} {
		if got := a.begin(c.client, "name=a.txt&session=s"+c.query, c.size); got.Code != c.want {
			t.Errorf("%s gets %d %s, want %d", name, got.Code, got.Body, c.want)
		}
	}
}

func token(share dtos.ShareDto) string { return strings.TrimPrefix(share.Path, "/s/") }

func TestHeadDoesNotCountAsADownload(t *testing.T) {
	a := start(t)
	uploaded := a.upload("a.txt", content)
	a.owner.Patch[dtos.ShareDto]("/shares/"+uploaded.ShareID, dtos.UpdateShareDto{MaxDownloads: new(1)})
	path := a.owner.Get[dtos.ShareDto]("/shares/"+uploaded.ShareID, nil).Path

	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"HEAD", path + "/f/" + uploaded.FileID, http.StatusOK},
		{"HEAD", path + "/all.zip", http.StatusOK},
		{"GET", path + "/f/" + uploaded.FileID, http.StatusOK},
		{"GET", path + "/f/" + uploaded.FileID, http.StatusGone},
		{"GET", path + "/all.zip", http.StatusGone},
	} {
		if w := a.send(a.Visitor(), c.method, c.path, ""); w.Code != c.want {
			t.Errorf("%s %s answers %d, want %d", c.method, c.path, w.Code, c.want)
		}
	}
}

func TestAFailedNotificationIsOnTheShare(t *testing.T) {
	a := start(t)
	box := a.box()
	target := "generic://127.0.0.1/hook"
	a.owner.Patch[dtos.ShareDto]("/shares/"+box.ID, dtos.UpdateShareDto{NotifyURL: &target, NotifyEnabled: new(true)})

	if w := a.send(a.Visitor(), "PUT", box.Path+"?name=bid.txt", content); w.Code != http.StatusCreated {
		t.Fatalf("the box answers %d %s", w.Code, w.Body)
	}

	if failed := a.GaveUp(); len(failed) != 1 || failed[0].Attempts != 1 {
		t.Errorf("the notification has these failures: %+v", failed)
	}
	if got := a.owner.Get[dtos.ShareDto]("/shares/"+box.ID, nil).NotifyLastError; !strings.Contains(got, "loopback") {
		t.Errorf("the share shows the error %q", got)
	}
}

func TestTheSweepRunsAtStartup(t *testing.T) {
	dir := t.TempDir()
	keepDatabase := func(c *config.Config) { c.DatabaseDir = dir }
	expired := func(client *gussettest.App) []*models.Share {
		shares, err := client.Get[*repositories.SharesRepository]().SweepableShares(0)
		if err != nil {
			t.Fatal(err)
		}
		return shares
	}

	t.Run("first process", func(t *testing.T) {
		a := start(t, keepDatabase)
		past := time.Now().Add(-365 * 24 * time.Hour)
		if err := a.Get[*repositories.SharesRepository]().Update(a.box().ID, ant.Set(&models.Shares.ExpiresAt, &past)); err != nil {
			t.Fatal(err)
		}
		if len(expired(a.App)) != 1 {
			t.Fatal("the share is not expired")
		}
	})

	second := gussettest.New(t, New, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		keepDatabase(c)
		c.UploadDir = t.TempDir()
	}})
	second.Settle()
	if len(expired(second)) != 0 {
		t.Error("the share is still there after the start")
	}
}

func TestTheCookieIsSecureBehindEachProxy(t *testing.T) {
	a := start(t)
	proxied := a.Visitor().With("X-Forwarded-Proto", "https")
	for client, want := range map[*gussettest.Client]bool{a.Visitor(): false, proxied: true} {
		w := client.Do("POST", "/auth/login", dtos.LoginDto{Username: "ann", Password: password})
		if got := w.Result().Cookies()[0].Secure; got != want {
			t.Errorf("Secure is %v, want %v", got, want)
		}
	}
}

func TestAPageOfThePublicOriginCanChangeData(t *testing.T) {
	a := start(t, func(c *config.Config) { c.PublicBaseURL = "https://Drop.example.com:443/files" })
	login := `{"username":"ann","password":"` + password + `"}`
	for origin, want := range map[string]int{"https://drop.example.com": http.StatusOK, "https://evil.example.com": http.StatusForbidden} {
		w := a.send(a.Visitor(), "POST", "/api/auth/login", login, "Origin", origin, "Content-Type", "application/json")
		if w.Code != want {
			t.Errorf("a page of %s gets %d, want %d", origin, w.Code, want)
		}
	}
}

func TestAHealthCheckAndALinkPreviewGetThePage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	a := start(t, func(c *config.Config) { c.WebStaticPath = dir })
	for _, path := range []string{"/", "/login", a.box().Path} {
		if w := a.send(a.Visitor(), "GET", path, "", "Accept", "*/*"); w.Code != http.StatusOK || w.Body.String() != index {
			t.Errorf("%s answers %d %s", path, w.Code, w.Body)
		}
	}
}

func TestResetPasswordReadsStdin(t *testing.T) {
	a := start(t)
	stdin, stdout, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdout.WriteString("batterystaple\n"); err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() { os.Stdin = old })

	if out, err := a.Command("reset-password", "ann"); err != nil || out != "password reset for ann; all sessions signed out" {
		t.Errorf("the command writes %q, %v", out, err)
	}
	a.owner.Fails("unauthorized", "GET", "/auth/me", nil)
	a.signIn("ann", "batterystaple")
}
