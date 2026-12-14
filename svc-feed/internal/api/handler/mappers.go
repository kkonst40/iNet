package handler

import (
	"github.com/kkonst40/svc-feed/internal/api/dto"
	"github.com/kkonst40/svc-feed/internal/domain/model"
)

func PostToDTO(post model.Post) dto.PostResponse {
	photos := make([]dto.PostPhotoResponse, 0, len(post.Photos))
	for _, photo := range post.Photos {
		photos = append(photos, dto.PostPhotoResponse{
			ID:       photo.MediaID,
			URL:      photo.URL,
			ThumbURL: photo.ThumbURL,
			Width:    photo.Width,
			Height:   photo.Height,
			Position: photo.Position,
		})
	}

	return dto.PostResponse{
		ID:             post.ID,
		AuthorID:       post.AuthorID,
		AuthorLogin:    post.AuthorLogin,
		AuthorNickname: post.AuthorNickname,
		Text:           post.Text,
		CreatedAt:      post.CreatedAt,
		LikesCount:     post.LikesCount,
		CommentsCount:  post.CommentsCount,
		LikedByMe:      post.LikedByMe,
		Photos:         photos,
	}
}

func PostsToDTO(posts []model.Post) []dto.PostResponse {
	result := make([]dto.PostResponse, 0, len(posts))
	for _, post := range posts {
		result = append(result, PostToDTO(post))
	}

	return result
}
