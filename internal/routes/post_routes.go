package routes

import (
	"time"

	"fiberbackend/internal/middleware"

	"github.com/gofiber/fiber/v3"
)

// imageBodyLimit is a per-route body pre-check for the 1MB image upload endpoint.
func imageBodyLimit(c fiber.Ctx) error {
	if c.Request().Header.ContentLength() > 1*1024*1024 {
		return fiber.ErrRequestEntityTooLarge
	}
	return c.Next()
}

func (r *Routes) setupPostRoutes(api fiber.Router) {
	posts := api.Group("/posts")
	reportRateLimit := middleware.FixedWindowRateLimiterWithCache(r.cache, "posts:report", 10, time.Hour)
	// Creating posts is capped at the same 10/hour budget as reporting: cheap
	// enough for legitimate authors, expensive enough to stop spam floods.
	createPostRateLimit := middleware.FixedWindowRateLimiterWithCache(r.cache, "posts:create", 10, time.Hour)
	commentReportRateLimit := middleware.FixedWindowRateLimiterWithCache(r.cache, "comments:report", 10, time.Hour)
	// Views are open to anonymous visitors, so cap how many a single client
	// can send (dedup already makes repeats no-ops; this limits DB lookups).
	viewRateLimit := middleware.FixedWindowRateLimiterWithCache(r.cache, "posts:view", 60, time.Minute)
	{
		posts.Post("", r.authMiddleware.Auth(), createPostRateLimit, r.postHandler.CreatePost)
		posts.Get("/stats", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postStatsHandler.GetStats)
		posts.Get("/stats/engagement", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postStatsHandler.GetEngagement)
		posts.Get("/reports", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postReportHandler.ListReportedPosts)
		posts.Get("/reports/stats", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postReportHandler.GetReportStats)
		posts.Get("/random", r.postHandler.GetPostsRandom)
		posts.Get("/trending", r.postHandler.GetPostsTrending)
		posts.Get("/me", r.authMiddleware.Auth(), r.postHandler.GetMyPosts)
		posts.Get("/me/analytics", r.authMiddleware.Auth(), r.postHandler.GetMyPostsAnalytics)
		posts.Get("/me/analytics/likes-by-month", r.authMiddleware.Auth(), r.postHandler.GetMyPostsLikesByMonth)
		posts.Get("/me/comments", r.authMiddleware.Auth(), r.commentHandler.GetCommentsOnMyPosts)
		posts.Get("/me/comments/counts", r.authMiddleware.Auth(), r.commentHandler.GetCommentCountsOnMyPosts)
		posts.Get("/me/:id", r.authMiddleware.Auth(), r.postHandler.GetMyPost)
		posts.Put("/me/:id", r.authMiddleware.Auth(), r.postHandler.UpdateMyPost)
		posts.Delete("/me/:id", r.authMiddleware.Auth(), r.postHandler.DeleteMyPost)
		posts.Get("/feed/for-you", r.authMiddleware.Auth(), r.postHandler.GetPostsForYou)
		posts.Post("/image", r.authMiddleware.Auth(), imageBodyLimit, r.postHandler.UploadImagePosts)
		posts.Get("/sitemap", r.postHandler.GetPostsForSitemap)
		posts.Get("/username/:username", r.postHandler.GetPostsByUsername)
		posts.Get("/u/:username/:slug", r.postHandler.GetPostBySlugAndUsername)
		posts.Get("/tag/:tag", r.postHandler.GetPostsByTag)
		posts.Get("", r.postHandler.GetPosts)
		posts.Put("/:id", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postHandler.UpdatePost)
		posts.Delete("/:id", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postHandler.DeletePost)
		posts.Get("/:id", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postHandler.GetPost)

		// Report and moderation routes
		posts.Post("/:id/reports", r.authMiddleware.Auth(), reportRateLimit, r.postReportHandler.ReportPost)
		posts.Get("/:id/reports", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postReportHandler.ListPostReports)
		posts.Post("/:id/moderation", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postReportHandler.ModeratePost)
		posts.Get("/:id/moderation", r.authMiddleware.Auth(), r.authMiddleware.AuthAdmin(), r.postReportHandler.ListModerationActions)

		// Comment routes
		posts.Get("/:id/comments", r.commentHandler.GetCommentsByPostID)
		posts.Post("/:id/comments", r.authMiddleware.Auth(), r.commentHandler.CreateComment)
		posts.Put("/:id/comments/:comment_id", r.authMiddleware.Auth(), r.commentHandler.UpdateComment)
		posts.Delete("/:id/comments/:comment_id", r.authMiddleware.Auth(), r.commentHandler.DeleteComment)
		posts.Patch("/:id/comments/:comment_id/status", r.authMiddleware.Auth(), r.commentHandler.UpdateCommentStatus)
		posts.Post("/:id/comments/:comment_id/reports", r.authMiddleware.Auth(), commentReportRateLimit, r.commentHandler.ReportComment)
		posts.Get("/:id/comments/:comment_id/reports", r.authMiddleware.Auth(), r.commentHandler.ListCommentReports)
		posts.Patch("/:id/comments/:comment_id/reports", r.authMiddleware.Auth(), r.commentHandler.ResolveCommentReports)

		// View routes
		posts.Post("/:id/view", r.authMiddleware.OptionalAuth(), viewRateLimit, r.postViewHandler.RecordView)
		posts.Get("/:id/views", r.authMiddleware.Auth(), r.postViewHandler.GetPostViews)
		posts.Get("/:id/view-stats", r.postViewHandler.GetPostViewStats)
		posts.Get("/:id/viewed", r.authMiddleware.Auth(), r.postViewHandler.CheckUserViewed)

		// Like routes
		posts.Post("/:id/like", r.authMiddleware.Auth(), r.postLikeHandler.LikePost)
		posts.Delete("/:id/like", r.authMiddleware.Auth(), r.postLikeHandler.UnlikePost)
		posts.Get("/:id/likes", r.postLikeHandler.GetPostLikes)
		posts.Get("/:id/like-stats", r.postLikeHandler.GetPostLikeStats)
		posts.Get("/:id/liked", r.authMiddleware.Auth(), r.postLikeHandler.CheckUserLiked)
	}
}
