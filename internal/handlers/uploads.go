package handlers

import (
	"io"
	"mime"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
	"bureaucat/internal/uploads"
)

var inlineMediaTypes = map[string]bool{
	"image/png":       true,
	"image/jpeg":      true,
	"image/gif":       true,
	"image/webp":      true,
	"application/pdf": true,
}

// UploadHandler handles file upload endpoints.
type UploadHandler struct {
	store         store.Querier
	uploadService *uploads.Service
}

// NewUploadHandler creates a new upload handler.
func NewUploadHandler(store store.Querier, uploadService *uploads.Service) *UploadHandler {
	return &UploadHandler{
		store:         store,
		uploadService: uploadService,
	}
}

// UploadResponse represents the response after a successful upload.
type UploadResponse struct {
	ID       uuid.UUID `json:"id"`
	Filename string    `json:"filename"`
	MimeType string    `json:"mime_type"`
	Size     int64     `json:"size_bytes"`
	URL      string    `json:"url"`
}

// Upload handles file uploads.
//
//	@Summary		Upload file
//	@Description	Upload a file (images, PDFs, documents). Max 10MB.
//	@Tags			Uploads
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			file	formData	file	true	"File to upload"
//	@Success		201		{object}	UploadResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/uploads [post]
func (h *UploadHandler) Upload(c *echo.Context) error {
	// Get current user ID from auth middleware
	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	// Get file from request
	file, err := c.FormFile("file")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "file is required")
	}

	// Save file to S3
	result, err := h.uploadService.SaveFile(file)
	if err != nil {
		if err == uploads.ErrFileTooLarge {
			return echo.NewHTTPError(http.StatusBadRequest, "file exceeds maximum size (10MB)")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save file")
	}

	ctx := c.Request().Context()

	// Save upload record to database
	upload, err := h.store.CreateUpload(ctx, store.CreateUploadParams{
		Filename:   file.Filename,
		StoredName: result.StoredName,
		MimeType:   result.MimeType,
		SizeBytes:  result.SizeBytes,
		UploadedBy: userID,
	})
	if err != nil {
		// Clean up the S3 object on database error
		h.uploadService.DeleteFile(result.StoredName)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save upload record")
	}

	return c.JSON(http.StatusCreated, UploadResponse{
		ID:       upload.ID,
		Filename: upload.Filename,
		MimeType: upload.MimeType,
		Size:     upload.SizeBytes,
		URL:      "/api/v1/uploads/" + upload.ID.String(),
	})
}

// Serve serves an uploaded file by streaming it from S3.
//
//	@Summary		Serve uploaded file
//	@Description	Serve a previously uploaded file by its ID. Accepts a Bearer token or the access_token cookie.
//	@Tags			Uploads
//	@Produce		octet-stream
//	@Param			id	path	string	true	"Upload ID"
//	@Success		200
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/uploads/{id} [get]
func (h *UploadHandler) Serve(c *echo.Context) error {
	uploadIDStr := c.Param("id")
	uploadID, err := uuid.Parse(uploadIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid upload ID")
	}

	ctx := c.Request().Context()

	// Get upload record
	upload, err := h.store.GetUploadByID(ctx, uploadID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "upload not found")
	}
	if grant, ok := auth.PATGrantFromContext(ctx); ok && !grant.AllProjects {
		userID, _ := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
		visible, err := h.store.UploadVisibleInProjects(ctx, store.UploadVisibleInProjectsParams{
			UploadID:   uploadID,
			UserID:     userID,
			ProjectIds: grant.AllowedProjectIDs(),
		})
		if err != nil || !visible.Valid || !visible.Bool {
			return echo.NewHTTPError(http.StatusNotFound, "upload not found")
		}
	}

	// Stream file from S3
	reader, err := h.uploadService.GetFile(upload.StoredName)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "file not found")
	}
	defer reader.Close()

	header := c.Response().Header()
	header.Set("Content-Type", upload.MimeType)
	header.Set("Cache-Control", "private, max-age=3600")
	header.Set("X-Content-Type-Options", "nosniff")
	// The stored MIME type is client-supplied, so anything that could execute on our origin is forced to download.
	if mediaType, _, _ := mime.ParseMediaType(upload.MimeType); !inlineMediaTypes[mediaType] {
		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": upload.Filename})
		if disposition == "" {
			disposition = "attachment"
		}
		header.Set("Content-Disposition", disposition)
	}

	c.Response().WriteHeader(http.StatusOK)
	_, err = io.Copy(c.Response(), reader)
	return err
}
