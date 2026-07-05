package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"
)

// testClient wraps an http.Client with Bearer token management.
type testClient struct {
	*http.Client
	accessToken string
	jar         http.CookieJar
}

func newTestClient(t *testing.T, transport http.RoundTripper) *testClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &testClient{
		Client: &http.Client{Transport: transport, Jar: jar},
		jar:    jar,
	}
}

// newRequest adds Authorization header if we have an access token.
func (c *testClient) newRequest(method, urlStr string, body []byte) (*http.Request, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, urlStr, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}
	return req, nil
}

func (c *testClient) doJSON(t *testing.T, req *http.Request, wantStatus int, out any) {
	t.Helper()
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != wantStatus {
		var detail struct {
			Detail string `json:"detail"`
		}
		json.Unmarshal(rawBody, &detail)
		t.Fatalf("%s %s status=%d, want=%d detail=%q body=%s", req.Method, req.URL.Path, res.StatusCode, wantStatus, detail.Detail, string(rawBody))
	}
	if out != nil {
		if err := json.Unmarshal(rawBody, out); err != nil {
			t.Fatal(err)
		}
	}
}

type loginResult struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
}

type setupResult struct {
	User        apiUser `json:"user"`
	AccessToken string  `json:"access_token"`
}

// loginViaAPI performs login and stores the access token on the client.
func loginViaAPI(t *testing.T, c *testClient, baseURL, email, password string) {
	t.Helper()
	var result loginResult
	postJSONT(t, c, baseURL+"/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, http.StatusOK, &result)
	c.accessToken = result.AccessToken
}

// setupAdminViaAPI creates the initial admin and stores the access token.
func setupAdminViaAPI(t *testing.T, c *testClient, baseURL, displayName, email, password string) {
	t.Helper()
	var result setupResult
	postJSONT(t, c, baseURL+"/v1/setup/admin", map[string]string{
		"display_name": displayName,
		"email":        email,
		"password":     password,
	}, http.StatusCreated, &result)
	c.accessToken = result.AccessToken
}

// createLeaderViaAPI creates a project_leader user (admin must be authenticated).
func createLeaderViaAPI(t *testing.T, c *testClient, baseURL, displayName, email string) apiUser {
	t.Helper()
	var user apiUser
	postJSONT(t, c, baseURL+"/v1/admin/users", map[string]string{
		"display_name": displayName,
		"email":        email,
		"password":     "Leader123!",
	}, http.StatusCreated, &user)
	return user
}

func getJSONT(t *testing.T, c *testClient, urlStr string, wantStatus int, out any) {
	t.Helper()
	req, err := c.newRequest(http.MethodGet, urlStr, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, out)
}

func postJSONT(t *testing.T, c *testClient, urlStr string, body any, wantStatus int, out any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := c.newRequest(http.MethodPost, urlStr, data)
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, out)
}

func patchJSONT(t *testing.T, c *testClient, urlStr string, body any, wantStatus int, out any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := c.newRequest(http.MethodPatch, urlStr, data)
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, out)
}

func expectStatusT(t *testing.T, c *testClient, method, urlStr string, wantStatus int, body any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := c.newRequest(method, urlStr, data)
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, nil)
}

func expectJSONDetailT(t *testing.T, c *testClient, method, urlStr string, body any, wantStatus int, wantDetail string) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := c.newRequest(method, urlStr, data)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawBody, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s status=%d, want=%d body=%s", method, req.URL.Path, res.StatusCode, wantStatus, string(rawBody))
	}
	var detail struct {
		Detail string `json:"detail"`
	}
	json.Unmarshal(rawBody, &detail)
	if detail.Detail != wantDetail {
		t.Fatalf("detail=%q, want=%q", detail.Detail, wantDetail)
	}
}

func doMultipartUpload(t *testing.T, c *testClient, urlStr, field, filename string, content []byte, wantStatus int, out any) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	w.Close()
	req, err := http.NewRequest(http.MethodPost, urlStr, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}
	c.doJSON(t, req, wantStatus, out)
}

func doDownload(t *testing.T, c *testClient, urlStr string, wantStatus int) []byte {
	t.Helper()
	req, err := c.newRequest(http.MethodGet, urlStr, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != wantStatus {
		t.Fatalf("GET %s status=%d, want=%d", req.URL.Path, res.StatusCode, wantStatus)
	}
	data, _ := io.ReadAll(res.Body)
	return data
}

func hasRole(roles []string, role string) bool {
	for _, item := range roles {
		if item == role {
			return true
		}
	}
	return false
}

func refreshTokenFromJar(t *testing.T, c *testClient, baseURL string) *http.Cookie {
	t.Helper()
	// The refresh_token cookie has Path=/v1, so look it up under that path.
	parsed, err := url.Parse(baseURL + "/v1/refresh-helper")
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range c.jar.Cookies(parsed) {
		if cookie.Name == "refresh_token" {
			return cookie
		}
	}
	t.Fatal("cookie jar missing refresh_token")
	return nil
}
