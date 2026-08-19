package httpapi

import (
	"context"
	"errors"
	"example.com/cry063/offlinepack/internal/application"
	"example.com/cry063/offlinepack/internal/domain"
	"example.com/cry063/offlinepack/internal/middleware"
	"example.com/cry063/offlinepack/internal/repository"
	"example.com/cry063/offlinepack/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"net/http"
	"strconv"
)

type API struct{ App *application.App }

func Routes(app *application.App, log *zap.Logger) *gin.Engine {
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.SecurityHeaders(), middleware.Recovery(log), middleware.Actor())
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ready"}) })
	api := &API{App: app}
	v1 := r.Group("/api/v1")
	v1.GET("/packages", api.listPackages)
	v1.POST("/packages", api.createPackage)
	v1.POST("/packages/:id/submit", api.submit)
	v1.POST("/packages/:id/publish", api.publishPackage)
	v1.POST("/packages/:id/revoke", api.revokePackage)
	v1.POST("/versions", api.buildVersion)
	v1.POST("/versions/:id/complete", api.completeBuild)
	v1.POST("/versions/:id/publish", api.publishVersion)
	v1.POST("/claims", api.claim)
	v1.POST("/claims/:id/start", api.startClaim)
	v1.POST("/claims/:id/verify", api.verifyClaim)
	v1.POST("/claims/:id/fail", api.failClaim)
	v1.POST("/claims/:id/retry", api.retryClaim)
	v1.GET("/quota", api.quota)
	v1.POST("/quota/preview", api.preview)
	v1.POST("/quota/confirm", api.confirm)
	v1.POST("/quota/restore/:id", api.restore)
	v1.GET("/diagnostics", api.diagnostics)
	v1.GET("/audits", api.audits)
	return r
}
func (a *API) problem(c *gin.Context, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, domain.ErrNotFound) {
		code = http.StatusNotFound
	} else if errors.Is(err, domain.ErrForbidden) {
		code = http.StatusForbidden
	} else if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrQuotaExceeded) || errors.Is(err, domain.ErrInvalidState) {
		code = http.StatusConflict
	} else if errors.Is(err, domain.ErrValidation) {
		code = http.StatusBadRequest
	}
	c.AbortWithStatusJSON(code, gin.H{"code": http.StatusText(code), "message": err.Error(), "request_id": c.GetString("request_id")})
}
func (a *API) listPackages(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	out, err := a.App.Catalog.List(c, repository.PackageFilter{Query: c.Query("q"), Audience: c.Query("audience"), Status: domain.PackageStatus(c.Query("status")), Page: page, PageSize: size})
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, out)
}

type createPackageRequest struct {
	CourseID      string `json:"course_id"`
	Title         string `json:"title"`
	Audience      string `json:"audience"`
	QuotaBytes    int64  `json:"quota_bytes"`
	RetentionDays int    `json:"retention_days"`
}

func (a *API) createPackage(c *gin.Context) {
	var in createPackageRequest
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	p, err := a.App.Catalog.Create(c, middleware.GetActor(c), serviceCreate(in), c.GetHeader("Idempotency-Key"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(201, p)
}
func serviceCreate(in createPackageRequest) service.CreatePackageInput {
	return service.CreatePackageInput{CourseID: in.CourseID, Title: in.Title, Audience: in.Audience, QuotaBytes: in.QuotaBytes, RetentionDays: in.RetentionDays}
}
func (a *API) submit(c *gin.Context)         { a.movePackage(c, a.App.Catalog.Submit) }
func (a *API) publishPackage(c *gin.Context) { a.movePackage(c, a.App.Catalog.Publish) }
func (a *API) revokePackage(c *gin.Context)  { a.movePackage(c, a.App.Catalog.Revoke) }

type packageMove func(context.Context, string, string) (domain.Package, error)

func (a *API) movePackage(c *gin.Context, fn packageMove) {
	p, err := fn(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, p)
}

type versionRequest struct {
	PackageID  string            `json:"package_id"`
	Version    string            `json:"version"`
	Manifest   map[string]string `json:"manifest"`
	SizeBytes  int64             `json:"size_bytes"`
	SHA256     string            `json:"sha256"`
	ReplacesID string            `json:"replaces_id"`
}

func (a *API) buildVersion(c *gin.Context) {
	var in versionRequest
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	v, b, err := a.App.Versions.StartBuild(c, middleware.GetActor(c), service.BuildInput{PackageID: in.PackageID, Version: in.Version, Manifest: in.Manifest, SizeBytes: in.SizeBytes, SHA256: in.SHA256, ReplacesID: in.ReplacesID}, c.GetHeader("Idempotency-Key"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(202, gin.H{"version": v, "build": b})
}
func (a *API) completeBuild(c *gin.Context) {
	v, err := a.App.Versions.CompleteBuild(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, v)
}
func (a *API) publishVersion(c *gin.Context) {
	v, err := a.App.Versions.Publish(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, v)
}

type claimRequest struct {
	VersionID string `json:"version_id"`
}

func (a *API) claim(c *gin.Context) {
	var in claimRequest
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	cl, err := a.App.Claims.Claim(c, service.ClaimInput{UserID: middleware.GetActor(c), VersionID: in.VersionID, IdempotencyKey: c.GetHeader("Idempotency-Key")})
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(201, cl)
}
func (a *API) startClaim(c *gin.Context) {
	cl, err := a.App.Claims.Start(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, cl)
}

type verifyRequest struct {
	SHA256 string `json:"sha256"`
}

func (a *API) verifyClaim(c *gin.Context) {
	var in verifyRequest
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	cl, err := a.App.Claims.Verify(c, middleware.GetActor(c), c.Param("id"), in.SHA256)
	if err != nil && !errors.Is(err, domain.ErrIntegrity) {
		a.problem(c, err)
		return
	}
	if err != nil {
		c.JSON(422, gin.H{"code": "INTEGRITY", "message": err.Error(), "claim": cl})
		return
	}
	c.JSON(200, cl)
}
func (a *API) failClaim(c *gin.Context) {
	var in struct {
		Reason string `json:"reason"`
	}
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	cl, err := a.App.Claims.Fail(c, middleware.GetActor(c), c.Param("id"), in.Reason)
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, cl)
}
func (a *API) retryClaim(c *gin.Context) {
	cl, err := a.App.Claims.Retry(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, cl)
}
func (a *API) quota(c *gin.Context) {
	q, err := a.App.Quota.Usage(c, middleware.GetActor(c))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, q)
}
func (a *API) preview(c *gin.Context) {
	var in struct {
		NeedBytes int64 `json:"need_bytes"`
	}
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	plan, err := a.App.Quota.Preview(c, middleware.GetActor(c), in.NeedBytes)
	if err != nil {
		a.problem(c, err)
		return
	}
	if err = a.App.Quota.SavePlan(c, plan); err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, plan)
}
func (a *API) confirm(c *gin.Context) {
	var in struct {
		PlanID string `json:"plan_id"`
	}
	if c.BindJSON(&in) != nil {
		a.problem(c, domain.ErrValidation)
		return
	}
	plan, err := a.App.Quota.Confirm(c, middleware.GetActor(c), in.PlanID)
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, plan)
}
func (a *API) restore(c *gin.Context) {
	entry, err := a.App.Quota.Restore(c, middleware.GetActor(c), c.Param("id"))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, entry)
}
func (a *API) diagnostics(c *gin.Context) {
	summary, err := a.App.Diagnostics.Summary(c, middleware.GetActor(c))
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, summary)
}
func (a *API) audits(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	events, err := a.App.Audit.List(c, middleware.GetActor(c), limit)
	if err != nil {
		a.problem(c, err)
		return
	}
	c.JSON(200, events)
}
