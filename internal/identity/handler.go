package identity

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"connectrpc.com/connect"
	v1 "github.com/luckyparakh/pulse/gen/pulse/identity/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	store Store
}

func NewHandler(s Store) *Handler {
	return &Handler{
		store: s,
	}
}

// Slug is used in URL, can have letter,digit and -
var slugChecker = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// CreateOrganization takes a Org details and creates Org in store
func (h *Handler) CreateOrganization(ctx context.Context, req *v1.CreateOrganizationRequest) (*v1.CreateOrganizationResponse, error) {
	name := strings.TrimSpace(req.Name)
	// Use RuneCount, user can give name in any language like Hindi, Tamil etc, so a letter may be of many characters.
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return nil, invalid("name must be between 1 to 100 characters")
	}

	slug := strings.TrimSpace(req.Slug)
	if n := len(slug); n < 3 || n > 40 || !slugChecker.MatchString(slug) {
		return nil, invalid("slug must be between 3 to 40 characters")
	}
	org := Organization{
		// NewV7 has timestamp and then random, it can be used to sort or order by
		ID:        uuid.NewV7(),
		Name:      name,
		Slug:      slug,
		CreatedAt: time.Now().UTC(),
	}
	if err := h.store.CreateOrganization(ctx, org); err != nil {
		return nil, coded(err)
	}
	return &v1.CreateOrganizationResponse{Organization: toProto(org)}, nil
}

func (h *Handler) GetOrganization(ctx context.Context, req *v1.GetOrganizationRequest) (*v1.GetOrganizationResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, invalid("id must be a UUID")
	}
	org, err := h.store.GetOrganization(ctx, id)
	if err != nil {
		return nil, coded(err)
	}
	return &v1.GetOrganizationResponse{Organization: toProto(org)}, nil
}

func invalid(msg string) error {
	// can return plain Go error but user will get code as unknown
	// where with Connect Error user will see code also like CodeInvalidArgument
	// GO error will type will disappear what user will get Bytes across the network and with unknwon code its hard for him to next action
	// But with code like CodeInvalidArgument, he can understand and take corrective action
	// == 1 plain Go error
	//    HTTP 500  body: {"code":"unknown","message":"slug is already taken"}         client sees code: unknown
	// == 2 connect.NewError(CodeAlreadyExists, …)
	//    HTTP 409  body: {"code":"already_exists","message":"slug is already taken"}  client sees code: already_exists
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}

func coded(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, ErrSlugTaken):
		return connect.NewError(connect.CodeAlreadyExists, err)
	}
	return err
}

func toProto(org Organization) *v1.Organization {
	return &v1.Organization{
		Id:        org.ID.String(),
		Name:      org.Name,
		Slug:      org.Slug,
		CreatedAt: timestamppb.New(org.CreatedAt),
	}
}
