//go:build integration

package integration

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"diary-api/internal/modules/identity"
	"diary-api/internal/modules/media"
	"diary-api/internal/platform/security"
	"diary-api/internal/platform/storage"
	"diary-api/tests/testutil"

	"github.com/go-chi/chi/v5"

	mediadomain "diary-api/internal/modules/media/domain"
	mediadto "diary-api/internal/modules/media/dto"
)

type mediaIntegrationFixture struct {
	router http.Handler
	db     *sql.DB
	root   string

	ownerID    int64
	writerID   int64
	readerID   int64
	strangerID int64

	ownerToken    string
	writerToken   string
	readerToken   string
	strangerToken string

	diaryID        int64
	sharedEntryID  int64
	privateEntryID int64
	otherEntryID   int64
}

func newMediaIntegrationFixture(
	t *testing.T,
) *mediaIntegrationFixture {

	t.Helper()

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	root := t.TempDir()

	store, err := storage.NewLocalStorage(root)

	if err != nil {
		t.Fatal(err)
	}

	// Register a media module using the same identity
	// configuration as the existing test router.
	//
	// The actual route registration is performed
	// in the helper described below.
	mediaRouter := newMediaTestRouter(
		t,
		db,
		manager,
		store,
	)

	// User creation uses the existing integration
	// test registration and login helpers.
	createUser := func(username string) (int64, string) {

		registerLoginTestUser(t, router, username)

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		token := readRefreshTestTokens(
			t,
			recorder,
		).AccessToken

		identity, err := manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		return identity.UserID, token
	}

	f := &mediaIntegrationFixture{
		router: mediaRouter,
		db:     db,
		root:   root,
	}

	f.ownerID, f.ownerToken = createUser("mediaowner")
	f.writerID, f.writerToken = createUser("mediawriter")
	f.readerID, f.readerToken = createUser("mediareader")
	f.strangerID, f.strangerToken = createUser("mediastranger")

	ctx := t.Context()

	f.diaryID = insertSearchTestDiary(
		t,
		ctx,
		db,
		f.ownerID,
		"Media Integration Diary",
		false,
	)

	insertSearchAuthorizationGrant(
		t, ctx, db,
		f.diaryID,
		f.writerID,
		f.ownerID,
		"READ_WRITE",
	)

	insertSearchAuthorizationGrant(
		t, ctx, db,
		f.diaryID,
		f.readerID,
		f.ownerID,
		"READ",
	)

	now := time.Now().UTC()

	f.sharedEntryID = insertSearchTestEntry(
		t, ctx, db,
		f.diaryID,
		f.ownerID,
		"Shared entry",
		"Shared attachments",
		now,
		false,
		"{}",
	)

	f.privateEntryID = insertSearchTestEntry(
		t, ctx, db,
		f.diaryID,
		f.writerID,
		"Private entry",
		"Private attachments",
		now,
		true,
		"{}",
	)

	f.otherEntryID = insertSearchTestEntry(
		t, ctx, db,
		f.diaryID,
		f.ownerID,
		"Another entry",
		"Resource isolation test",
		now,
		false,
		"{}",
	)

	return f
}

func newMediaTestRouter(
	t *testing.T,
	db *sql.DB,
	manager *security.TokenManager,
	store storage.Storage,
) http.Handler {

	t.Helper()

	identityModule, err := identity.NewModule(
		db,
		manager,
		30*24*time.Hour,
	)

	if err != nil {
		t.Fatal(err)
	}

	mediaModule := media.NewModule(
		db,
		store,
		mediadomain.DefaultAttachmentLimits(),
		identityModule.AuthenticationMiddleware(),
	)

	router := chi.NewRouter()

	router.Route("/api/v1", func(r chi.Router) {
		mediaModule.RegisterRoutes(r)
	})

	return router
}

func mediaAttachmentURL(
	diaryID int64,
	entryID int64,
) string {

	return fmt.Sprintf(
		"/api/v1/diaries/%d/entries/%d/attachments",
		diaryID,
		entryID,
	)
}

func mediaUploadRequest(
	t *testing.T,
	router http.Handler,
	token string,
	path string,
	filename string,
	content []byte,
) *httptest.ResponseRecorder {

	t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile(
		"file",
		filename,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(
		http.MethodPost,
		path,
		&body,
	)

	request.Header.Set(
		"Content-Type",
		writer.FormDataContentType(),
	)

	if token != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	return recorder
}

func mediaRequest(
	router http.Handler,
	method string,
	path string,
	token string,
	rangeHeader string,
) *httptest.ResponseRecorder {

	request := httptest.NewRequest(
		method,
		path,
		nil,
	)

	if token != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	return recorder
}

func assertMediaStatus(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	expected int,
) {

	t.Helper()

	if recorder.Code != expected {
		t.Fatalf(
			"expected HTTP %d, got %d: %s",
			expected,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func readMediaAttachment(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) mediadto.AttachmentResponse {

	t.Helper()

	assertMediaStatus(
		t,
		recorder,
		http.StatusCreated,
	)

	var result struct {
		Data mediadto.AttachmentResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Data.ID <= 0 {
		t.Fatal("invalid attachment ID")
	}

	return result.Data
}

func readMediaAttachments(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) []mediadto.AttachmentResponse {

	t.Helper()

	assertMediaStatus(
		t,
		recorder,
		http.StatusOK,
	)

	var result struct {
		Data []mediadto.AttachmentResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Data == nil {
		t.Fatal("expected non-nil attachment list")
	}

	return result.Data
}

func mediaTestPDF() []byte {

	return []byte(
		"%PDF-1.7\nMedia integration test\n%%EOF",
	)
}

func mediaTestJPEG() []byte {

	return []byte{
		0xff, 0xd8, 0xff, 0xe0,
		0x00, 0x10, 0x4a, 0x46,
		0x49, 0x46, 0x00, 0x01,
		0xff, 0xd9,
	}
}

func mediaTestMP4() []byte {

	content := make([]byte, 8192)

	binary.BigEndian.PutUint32(
		content[:4],
		20,
	)

	copy(content[4:8], "ftyp")
	copy(content[8:12], "mp42")
	copy(content[16:20], "mp42")

	for i := 20; i < len(content); i++ {
		content[i] = byte(i % 256)
	}

	return content
}

func TestMediaAttachmentLifecycle(t *testing.T) {

	f := newMediaIntegrationFixture(t)

	path := mediaAttachmentURL(
		f.diaryID,
		f.sharedEntryID,
	)

	files := []struct {
		filename    string
		mediaType   string
		contentType string
		content     []byte
	}{
		{
			filename:    "photo.jpg",
			mediaType:   "PHOTO",
			contentType: "image/jpeg",
			content:     mediaTestJPEG(),
		},
		{
			filename:    "video.mp4",
			mediaType:   "VIDEO",
			contentType: "video/mp4",
			content:     mediaTestMP4(),
		},
		{
			filename:    "document.pdf",
			mediaType:   "DOCUMENT",
			contentType: "application/pdf",
			content:     mediaTestPDF(),
		},
	}

	attachments := make(
		[]mediadto.AttachmentResponse,
		0,
		len(files),
	)

	for i, file := range files {

		recorder := mediaUploadRequest(
			t,
			f.router,
			f.ownerToken,
			path,
			file.filename,
			file.content,
		)

		attachment := readMediaAttachment(t, recorder)

		if attachment.MediaType != file.mediaType ||
			attachment.ContentType != file.contentType ||
			attachment.OriginalFilename != file.filename ||
			attachment.SizeBytes != int64(len(file.content)) ||
			attachment.SortOrder != int32(i) ||
			attachment.EntryID != f.sharedEntryID ||
			attachment.UploadedBy != f.ownerID {

			t.Fatalf(
				"incorrect attachment metadata: %+v",
				attachment,
			)
		}

		attachments = append(attachments, attachment)
	}

	t.Run("list_attachments", func(t *testing.T) {

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			path,
			f.ownerToken,
			"",
		)

		items := readMediaAttachments(t, recorder)

		if len(items) != len(files) {
			t.Fatal("incorrect attachment count")
		}

		for i, item := range items {
			if item.ID != attachments[i].ID {
				t.Fatal("incorrect attachment ordering")
			}
		}
	})

	t.Run("retrieve_original_files", func(t *testing.T) {

		for i, attachment := range attachments {

			contentPath := fmt.Sprintf(
				"%s/%d/content",
				path,
				attachment.ID,
			)

			recorder := mediaRequest(
				f.router,
				http.MethodGet,
				contentPath,
				f.ownerToken,
				"",
			)

			assertMediaStatus(t, recorder, http.StatusOK)

			if !bytes.Equal(
				recorder.Body.Bytes(),
				files[i].content,
			) {
				t.Fatal("attachment content was modified")
			}

			if recorder.Header().Get("Content-Type") !=
				files[i].contentType {

				t.Fatal("incorrect content type")
			}

			if recorder.Header().Get("Cache-Control") !=
				"no-store" {

				t.Fatal("missing cache protection")
			}
		}
	})

	t.Run("video_range_request", func(t *testing.T) {

		contentPath := fmt.Sprintf(
			"%s/%d/content",
			path,
			attachments[1].ID,
		)

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.ownerToken,
			"bytes=1024-2047",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusPartialContent,
		)

		if !bytes.Equal(
			recorder.Body.Bytes(),
			files[1].content[1024:2048],
		) {
			t.Fatal("incorrect video byte range")
		}

		if recorder.Header().Get("Content-Range") !=
			"bytes 1024-2047/8192" {

			t.Fatal("incorrect Content-Range header")
		}
	})

	t.Run("delete_attachment", func(t *testing.T) {

		id := attachments[2].ID

		var key string

		err := f.db.QueryRowContext(
			t.Context(),
			`SELECT storage_key
			 FROM entry_attachments
			 WHERE id = ?`,
			id,
		).Scan(&key)

		if err != nil {
			t.Fatal(err)
		}

		attachmentPath := fmt.Sprintf(
			"%s/%d",
			path,
			id,
		)

		recorder := mediaRequest(
			f.router,
			http.MethodDelete,
			attachmentPath,
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		var deletedAt sql.NullTime

		err = f.db.QueryRowContext(
			t.Context(),
			`SELECT deleted_at
			 FROM entry_attachments
			 WHERE id = ?`,
			id,
		).Scan(&deletedAt)

		if err != nil {
			t.Fatal(err)
		}

		if !deletedAt.Valid {
			t.Fatal("attachment was not soft-deleted")
		}

		_, err = os.Stat(
			filepath.Join(f.root, key),
		)

		if !os.IsNotExist(err) {
			t.Fatalf(
				"expected removed physical file, got %v",
				err,
			)
		}

		recorder = mediaRequest(
			f.router,
			http.MethodGet,
			attachmentPath+"/content",
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)

		recorder = mediaRequest(
			f.router,
			http.MethodGet,
			path,
			f.ownerToken,
			"",
		)

		items := readMediaAttachments(t, recorder)

		if len(items) != 2 {
			t.Fatal("deleted attachment still listed")
		}

		for _, item := range items {
			if item.ID == id {
				t.Fatal("deleted attachment is visible")
			}
		}
	})
}

func TestMediaAttachmentAuthorization(t *testing.T) {

	f := newMediaIntegrationFixture(t)

	path := mediaAttachmentURL(
		f.diaryID,
		f.sharedEntryID,
	)

	ownerAttachment := readMediaAttachment(
		t,
		mediaUploadRequest(
			t,
			f.router,
			f.ownerToken,
			path,
			"owner.pdf",
			mediaTestPDF(),
		),
	)

	writerAttachment := readMediaAttachment(
		t,
		mediaUploadRequest(
			t,
			f.router,
			f.writerToken,
			path,
			"writer.pdf",
			mediaTestPDF(),
		),
	)

	ownerPath := fmt.Sprintf(
		"%s/%d",
		path,
		ownerAttachment.ID,
	)

	writerPath := fmt.Sprintf(
		"%s/%d",
		path,
		writerAttachment.ID,
	)

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		status int
	}{
		{
			name:   "reader_can_list",
			method: http.MethodGet,
			path:   path,
			token:  f.readerToken,
			status: http.StatusOK,
		},
		{
			name:   "reader_can_download",
			method: http.MethodGet,
			path:   ownerPath + "/download",
			token:  f.readerToken,
			status: http.StatusOK,
		},
		{
			name:   "reader_cannot_delete",
			method: http.MethodDelete,
			path:   ownerPath,
			token:  f.readerToken,
			status: http.StatusForbidden,
		},
		{
			name:   "writer_cannot_delete_owner_attachment",
			method: http.MethodDelete,
			path:   ownerPath,
			token:  f.writerToken,
			status: http.StatusForbidden,
		},
		{
			name:   "stranger_cannot_list",
			method: http.MethodGet,
			path:   path,
			token:  f.strangerToken,
			status: http.StatusNotFound,
		},
		{
			name:   "stranger_cannot_retrieve",
			method: http.MethodGet,
			path:   ownerPath + "/content",
			token:  f.strangerToken,
			status: http.StatusNotFound,
		},
		{
			name:   "unauthenticated_request",
			method: http.MethodGet,
			path:   path,
			status: http.StatusUnauthorized,
		},
		{
			name:   "writer_can_delete_own_attachment",
			method: http.MethodDelete,
			path:   writerPath,
			token:  f.writerToken,
			status: http.StatusNoContent,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			recorder := mediaRequest(
				f.router,
				tt.method,
				tt.path,
				tt.token,
				"",
			)

			assertMediaStatus(
				t,
				recorder,
				tt.status,
			)
		})
	}

	t.Run("reader_cannot_upload", func(t *testing.T) {

		recorder := mediaUploadRequest(
			t,
			f.router,
			f.readerToken,
			path,
			"reader.pdf",
			mediaTestPDF(),
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusForbidden,
		)
	})

	t.Run("owner_can_delete_writer_attachment", func(t *testing.T) {

		attachment := readMediaAttachment(
			t,
			mediaUploadRequest(
				t,
				f.router,
				f.writerToken,
				path,
				"another.pdf",
				mediaTestPDF(),
			),
		)

		recorder := mediaRequest(
			f.router,
			http.MethodDelete,
			fmt.Sprintf("%s/%d", path, attachment.ID),
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNoContent,
		)
	})
}

func TestMediaAttachmentPrivacy(t *testing.T) {

	f := newMediaIntegrationFixture(t)

	privatePath := mediaAttachmentURL(
		f.diaryID,
		f.privateEntryID,
	)

	attachment := readMediaAttachment(
		t,
		mediaUploadRequest(
			t,
			f.router,
			f.writerToken,
			privatePath,
			"private.pdf",
			mediaTestPDF(),
		),
	)

	contentPath := fmt.Sprintf(
		"%s/%d/content",
		privatePath,
		attachment.ID,
	)

	t.Run("creator_can_retrieve", func(t *testing.T) {

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.writerToken,
			"",
		)

		assertMediaStatus(t, recorder, http.StatusOK)
	})

	t.Run("diary_owner_cannot_read_private_entry", func(t *testing.T) {

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("reader_cannot_read_private_entry", func(t *testing.T) {

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			privatePath,
			f.readerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("cross_entry_attachment_retrieval", func(t *testing.T) {

		wrongPath := fmt.Sprintf(
			"%s/%d/content",
			mediaAttachmentURL(
				f.diaryID,
				f.otherEntryID,
			),
			attachment.ID,
		)

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			wrongPath,
			f.writerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})
}

func TestMediaAttachmentAccessChanges(t *testing.T) {

	f := newMediaIntegrationFixture(t)

	path := mediaAttachmentURL(
		f.diaryID,
		f.sharedEntryID,
	)

	attachment := readMediaAttachment(
		t,
		mediaUploadRequest(
			t,
			f.router,
			f.ownerToken,
			path,
			"document.pdf",
			mediaTestPDF(),
		),
	)

	contentPath := fmt.Sprintf(
		"%s/%d/content",
		path,
		attachment.ID,
	)

	t.Run("immediate_access_revocation", func(t *testing.T) {

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.readerToken,
			"",
		)

		assertMediaStatus(t, recorder, http.StatusOK)

		_, err := f.db.ExecContext(
			t.Context(),
			`DELETE FROM diary_access
			 WHERE diary_id = ?
			   AND user_id = ?`,
			f.diaryID,
			f.readerID,
		)

		if err != nil {
			t.Fatal(err)
		}

		// Reuse the same access token.
		recorder = mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.readerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})

	t.Run("deleted_parent_entry", func(t *testing.T) {

		_, err := f.db.ExecContext(
			t.Context(),
			`UPDATE diary_entries
			 SET deleted_at = CURRENT_TIMESTAMP(6)
			 WHERE id = ?`,
			f.sharedEntryID,
		)

		if err != nil {
			t.Fatal(err)
		}

		recorder := mediaRequest(
			f.router,
			http.MethodGet,
			contentPath,
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)

		recorder = mediaRequest(
			f.router,
			http.MethodGet,
			path,
			f.ownerToken,
			"",
		)

		assertMediaStatus(
			t,
			recorder,
			http.StatusNotFound,
		)
	})
}

func TestMediaAttachmentValidation(t *testing.T) {

	f := newMediaIntegrationFixture(t)

	path := mediaAttachmentURL(
		f.diaryID,
		f.sharedEntryID,
	)

	tests := []struct {
		name     string
		filename string
		content  []byte
		status   int
	}{
		{
			name:     "unsupported_extension",
			filename: "document.exe",
			content:  []byte("MZ"),
			status:   http.StatusUnsupportedMediaType,
		},
		{
			name:     "fake_pdf",
			filename: "document.pdf",
			content:  []byte("This is not a PDF"),
			status:   http.StatusUnsupportedMediaType,
		},
		{
			name:     "empty_file",
			filename: "document.pdf",
			content:  []byte{},
			status:   http.StatusBadRequest,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			recorder := mediaUploadRequest(
				t,
				f.router,
				f.ownerToken,
				path,
				tt.filename,
				tt.content,
			)

			assertMediaStatus(
				t,
				recorder,
				tt.status,
			)
		})
	}

	var count int

	err := f.db.QueryRowContext(
		t.Context(),
		`SELECT COUNT(*)
		 FROM entry_attachments
		 WHERE entry_id = ?`,
		f.sharedEntryID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("invalid upload created database records")
	}

	files, err := os.ReadDir(f.root)

	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 0 {
		t.Fatal("invalid upload left physical files")
	}
}
