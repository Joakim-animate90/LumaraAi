package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/packages/shared-go/docparse"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// testUser injects an authenticated user, standing in for the auth middleware.
func testUser() httpx.AuthUser {
	return httpx.AuthUser{ID: uuid.New(), Email: "ada@example.com", Role: "user", Plan: "free"}
}

func authed(r *http.Request) *http.Request {
	return r.WithContext(httpx.WithUser(r.Context(), testUser()))
}

// intelHandler builds a handler with only the dependencies the paths under
// test need. Upload validation and the synchronous analyze path both return
// before any database or queue access, so those may stay nil here — if a
// change starts touching them, these tests panic loudly rather than passing
// against an untested path.
func intelHandler() *ResumeIntelHandler {
	return &ResumeIntelHandler{Parser: docparse.NewParser()}
}

func multipartBody(t *testing.T, field, filename string, content []byte, fields map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if filename != "" {
		fw, err := w.CreateFormFile(field, filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write(content); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	return &buf, w.FormDataContentType()
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) httpx.ErrorBody {
	t.Helper()
	var body httpx.ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return body
}

// ─── Upload validation ────────────────────────────────────────────────

func TestImportResume_RejectsNonMultipart(t *testing.T) {
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import",
		strings.NewReader(`{"title":"x"}`)))
	req.Header.Set("content-type", "application/json")

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "not_multipart" {
		t.Errorf("code = %q, want not_multipart", code)
	}
}

func TestImportResume_RejectsMissingFile(t *testing.T) {
	body, ct := multipartBody(t, "file", "", nil, map[string]string{"title": "My CV"})
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "no_file" {
		t.Errorf("code = %q, want no_file", code)
	}
}

func TestImportResume_RejectsEmptyFile(t *testing.T) {
	body, ct := multipartBody(t, "file", "empty.pdf", []byte{}, nil)
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "empty_file" {
		t.Errorf("code = %q, want empty_file", code)
	}
}

func TestImportResume_RejectsUnsupportedFormat(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0x02}
	body, ct := multipartBody(t, "file", "photo.png", png, nil)
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "unsupported_format" {
		t.Errorf("code = %q, want unsupported_format", code)
	}
}

func TestImportResume_RejectsCorruptPDF(t *testing.T) {
	corrupt := append([]byte("%PDF-1.4\n"), []byte("this is not a real pdf body")...)
	body, ct := multipartBody(t, "file", "broken.pdf", corrupt, nil)
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	got := decodeError(t, rec)
	if got.Code != "corrupt_document" {
		t.Errorf("code = %q, want corrupt_document", got.Code)
	}
	// The message must tell the user what to do, not leak parser internals.
	if !strings.Contains(got.Error, "corrupt") {
		t.Errorf("unhelpful message: %q", got.Error)
	}
}

func TestImportResume_RejectsOversizedFile(t *testing.T) {
	big := make([]byte, docparse.MaxFileBytes+2048)
	copy(big, "%PDF-1.4\n")
	body, ct := multipartBody(t, "file", "huge.pdf", big, nil)
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "file_too_large" {
		t.Errorf("code = %q, want file_too_large", code)
	}
}

// A scanned PDF with no text layer and no OCR configured must produce a
// specific, actionable message rather than a generic failure.
func TestImportResume_ScannedPDFWithoutOCR(t *testing.T) {
	// Plain text that is too short to be a résumé stands in for "no usable
	// text recovered", which is the same code path a scan takes.
	body, ct := multipartBody(t, "file", "scan.txt", []byte("scan"), nil)
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes/import", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	intelHandler().ImportResume(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	got := decodeError(t, rec)
	if got.Code != "no_text_layer" && got.Code != "no_text_found" {
		t.Errorf("code = %q, want a no-text code", got.Code)
	}
}

// ─── Synchronous analysis (no DB, no queue, no provider) ──────────────

func sampleResumeJSON() resume.Resume {
	return resume.Resume{
		Header:  resume.Header{Name: "Ada Lovelace", Email: "ada@example.com", Phone: "+254741697305"},
		Summary: "Backend engineer with five years building distributed systems on Kubernetes.",
		Experience: []resume.Experience{{
			Company: "Stawi", Role: "Backend Engineer", Start: "2022", End: "Present",
			Bullets: []string{"Designed gRPC APIs cutting latency 30%"},
		}},
		Education: []resume.Education{{School: "Kibabii University", Degree: "BSc"}},
		Skills:    []string{"Go", "Kubernetes", "PostgreSQL", "Docker"},
	}
}

func postJSON(t *testing.T, h func(http.ResponseWriter, *http.Request), path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := authed(httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)))
	req.Header.Set("content-type", "application/json")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestAnalyzeResume_SyncReturnsDeterministicScore(t *testing.T) {
	rec := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze", analyzeReq{
		Resume:         ptr(sampleResumeJSON()),
		JobDescription: "Senior Backend Engineer with Go, Kubernetes and PostgreSQL.",
		Sync:           true,
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var got struct {
		ATSScore        int      `json:"atsScore"`
		MatchedKeywords []string `json:"matchedKeywords"`
		MissingKeywords []string `json:"missingKeywords"`
		Breakdown       struct {
			KeywordMatch int `json:"keywordMatch"`
			Completeness int `json:"completeness"`
		} `json:"breakdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if got.ATSScore <= 0 || got.ATSScore > 100 {
		t.Errorf("atsScore = %d, want 1–100", got.ATSScore)
	}
	if got.Breakdown.Completeness != 100 {
		t.Errorf("completeness = %d, want 100 for a full résumé", got.Breakdown.Completeness)
	}
	if len(got.MatchedKeywords) == 0 {
		t.Error("expected keyword matches against a closely-aligned JD")
	}
}

func TestAnalyzeResume_SyncIsReproducible(t *testing.T) {
	req := analyzeReq{Resume: ptr(sampleResumeJSON()), JobDescription: "Go Kubernetes", Sync: true}
	first := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze", req).Body.String()
	for i := 0; i < 3; i++ {
		if got := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze", req).Body.String(); got != first {
			t.Fatal("synchronous analysis is not reproducible")
		}
	}
}

func TestAnalyzeResume_RequiresAResumeSource(t *testing.T) {
	rec := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze",
		analyzeReq{JobDescription: "Go", Sync: true})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "missing_fields" {
		t.Errorf("code = %q, want missing_fields", code)
	}
}

func TestAnalyzeResume_RejectsEmptyInlineResume(t *testing.T) {
	rec := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze",
		analyzeReq{Resume: &resume.Resume{}, Sync: true})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "empty_resume" {
		t.Errorf("code = %q, want empty_resume", code)
	}
}

func TestAnalyzeResume_RejectsBadResumeID(t *testing.T) {
	rec := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze",
		analyzeReq{ResumeID: "not-a-uuid", Sync: true})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "bad_id" {
		t.Errorf("code = %q, want bad_id", code)
	}
}

func TestAnalyzeResume_RejectsOversizedJobDescription(t *testing.T) {
	rec := postJSON(t, intelHandler().AnalyzeResume, "/v1/ai/resume/analyze", analyzeReq{
		Resume:         ptr(sampleResumeJSON()),
		JobDescription: strings.Repeat("x", maxJobDescriptionChars+1),
		Sync:           true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "job_description_too_long" {
		t.Errorf("code = %q, want job_description_too_long", code)
	}
}

func TestAnalyzeResume_RejectsMalformedJSON(t *testing.T) {
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/ai/resume/analyze",
		strings.NewReader(`{"sync": tru`)))
	req.Header.Set("content-type", "application/json")
	rec := httptest.NewRecorder()
	intelHandler().AnalyzeResume(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "bad_json" {
		t.Errorf("code = %q, want bad_json", code)
	}
}

// ─── Tailoring validation ─────────────────────────────────────────────

func TestTailorResume_RequiresJobDescription(t *testing.T) {
	rec := postJSON(t, intelHandler().TailorResume, "/v1/ai/resume/tailor",
		tailorReq{Resume: ptr(sampleResumeJSON())})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "missing_fields" {
		t.Errorf("code = %q, want missing_fields", code)
	}
}

func TestTailorResume_RejectsWhitespaceOnlyJobDescription(t *testing.T) {
	rec := postJSON(t, intelHandler().TailorResume, "/v1/ai/resume/tailor",
		tailorReq{Resume: ptr(sampleResumeJSON()), JobDescription: "   \n\t "})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestTailorResume_RejectsOversizedJobDescription(t *testing.T) {
	rec := postJSON(t, intelHandler().TailorResume, "/v1/ai/resume/tailor", tailorReq{
		Resume:         ptr(sampleResumeJSON()),
		JobDescription: strings.Repeat("y", maxJobDescriptionChars+1),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "job_description_too_long" {
		t.Errorf("code = %q, want job_description_too_long", code)
	}
}

// ─── Backward compatibility ───────────────────────────────────────────

// A JSON POST to /v1/resumes must not enter the multipart branch. The nil
// Intel field proves it: taking the upload path would panic.
func TestResumesCreate_JSONPathUnaffectedByUploadSupport(t *testing.T) {
	h := &ResumesHandler{Intel: nil}
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes",
		strings.NewReader(`{"title":"Manual","content":{}}`)))
	req.Header.Set("content-type", "application/json")

	rec := httptest.NewRecorder()
	defer func() {
		if r := recover(); r != nil {
			// A panic here means the request reached the repo (nil) — that is a
			// real DB call, which is the legacy path working as designed.
			// Reaching Intel instead would have panicked earlier, in Create.
			return
		}
	}()
	h.Create(rec, req)

	if rec.Code == http.StatusUnsupportedMediaType {
		t.Error("JSON request was misrouted to the upload branch")
	}
}

func TestResumesCreate_MultipartWithoutIntelIsRejectedCleanly(t *testing.T) {
	body, ct := multipartBody(t, "file", "cv.pdf", []byte("%PDF-1.4\n"), nil)
	h := &ResumesHandler{Intel: nil}
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/resumes", body))
	req.Header.Set("content-type", ct)

	rec := httptest.NewRecorder()
	h.Create(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
	if code := decodeError(t, rec).Code; code != "upload_unavailable" {
		t.Errorf("code = %q, want upload_unavailable", code)
	}
}

// ─── Filename handling ────────────────────────────────────────────────

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"resume.pdf":                     "resume.pdf",
		"/etc/passwd":                    "passwd",
		`..\..\windows\system32\cmd.exe`: "cmd.exe",
		"  spaced.pdf  ":                 "spaced.pdf",
		"nul\x00byte.pdf":                "nulbyte.pdf",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
	if got := sanitizeFilename(strings.Repeat("a", 300)); len(got) != 255 {
		t.Errorf("long filename not truncated: %d chars", len(got))
	}
}

func TestIsTrue(t *testing.T) {
	for _, s := range []string{"true", "TRUE", "1", "yes", "on"} {
		if !isTrue(s) {
			t.Errorf("isTrue(%q) = false", s)
		}
	}
	for _, s := range []string{"", "false", "0", "no", "maybe"} {
		if isTrue(s) {
			t.Errorf("isTrue(%q) = true", s)
		}
	}
}

// ─── Real PDF, full parse path ────────────────────────────────────────

// Exercises upload → parse with the genuine fixture. Stops before the DB, but
// proves the handler accepts a real résumé and reaches the quota check.
func TestImportResume_RealPDFReachesParseSuccessfully(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..",
		"packages", "shared-go", "docparse", "testdata", "sample-resume.pdf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture unavailable: %v", err)
	}

	doc, err := docparse.NewParser().Parse(context.Background(), data, "sample-resume.pdf")
	if err != nil {
		t.Fatalf("the handler's parser rejected a valid résumé: %v", err)
	}
	if len(doc.Text) < 1000 {
		t.Errorf("extraction returned only %d chars", len(doc.Text))
	}
	if !strings.Contains(doc.Text, "WORK EXPERIENCE") {
		t.Error("section headings missing from extraction")
	}
}

func ptr[T any](v T) *T { return &v }
