# API route index
Prefix `/api/v1`. All routes except health, ready, register, login, login/2fa, refresh, forgot-password and reset-password require authentication. Consult DTOs and existing docs for payloads.

| Method | Path |
|---|---|
| GET | /health, /ready |
| POST | /auth/register, /auth/login, /auth/login/2fa, /auth/refresh |
| POST | /auth/logout, /auth/logout-all, /auth/forgot-password, /auth/reset-password |
| POST | /auth/request-email-verification, /auth/verify-email |
| GET, PATCH, DELETE | /users/me |
| PUT | /users/me/password |
| GET | /users/me/sessions |
| DELETE | /users/me/sessions/{id} |
| POST | /users/me/2fa/setup, /users/me/2fa/enable, /users/me/2fa/disable, /users/me/2fa/recovery-codes/regenerate |
| GET | /users/me/2fa/recovery-codes |
| GET, POST | /diaries/ |
| GET, PATCH, DELETE | /diaries/{id} |
| GET, POST | /diaries/{id}/entries |
| GET, PATCH, DELETE | /diaries/{id}/entries/{entryId} |
| GET | /entries/search |
| GET, POST | /diaries/{id}/access |
| PATCH, DELETE | /diaries/{id}/access/{userId} |
| GET, POST | /diaries/{id}/entries/{entryId}/attachments |
| GET, HEAD | /diaries/{id}/entries/{entryId}/attachments/{attachmentId}/content |
| GET | /diaries/{id}/entries/{entryId}/attachments/{attachmentId}/download |
| DELETE | /diaries/{id}/entries/{entryId}/attachments/{attachmentId} |
