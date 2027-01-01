package domain

import (
	"errors"
	"time"
)

var (
	ErrCommentUnavailable      = errors.New("comment inbox unavailable")
	ErrCommentNotFound         = errors.New("comment not found")
	ErrCommentAlreadyAttempted = errors.New("reply already sent or awaiting verification")
	ErrCommentWindowClosed     = errors.New("private reply window is closed or unverified")
	ErrCommentUnconfirmed      = errors.New("reply delivery could not be confirmed")
	ErrCommentInvalid          = errors.New("invalid comment reply")
)

// InboxComment is an incoming, workspace-scoped Facebook Page comment.
type InboxComment struct {
	PageID            string             `json:"pageId"`
	PageName          string             `json:"pageName"`
	PostID            string             `json:"postId"`
	CommentID         string             `json:"commentId"`
	SenderID          string             `json:"senderId"`
	SenderName        string             `json:"senderName"`
	Message           string             `json:"message"`
	CommentAt         *time.Time         `json:"commentAt"`
	ReceivedAt        time.Time          `json:"receivedAt"`
	PublicState       string             `json:"publicState"`
	PrivateState      string             `json:"privateState"`
	PublicReplyID     string             `json:"publicReplyId,omitempty"`
	PrivateReplyID    string             `json:"privateReplyId,omitempty"`
	PublicDiagnostic  *CommentDiagnostic `json:"publicDiagnostic,omitempty"`
	PrivateDiagnostic *CommentDiagnostic `json:"privateDiagnostic,omitempty"`
}

// CommentDiagnostic deliberately excludes raw provider messages and credentials.
type CommentDiagnostic struct {
	Issue       string     `json:"issue"`
	MetaCode    int        `json:"metaCode,omitempty"`
	MetaSubcode int        `json:"metaSubcode,omitempty"`
	HTTPStatus  int        `json:"httpStatus,omitempty"`
	AttemptedAt *time.Time `json:"attemptedAt,omitempty"`
}
