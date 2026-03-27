package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	runtime_types "github.com/oapi-codegen/runtime/types"
	"github.com/tecs/pvz-service/internal/auth"
	"github.com/tecs/pvz-service/internal/domain"
	"github.com/tecs/pvz-service/internal/service"
	openapi "github.com/tecs/pvz-service/internal/transport/http"
)

type Handler struct {
	svc *service.Service
	jwt *auth.JWTManager
}

func NewHandler(svc *service.Service, jwt *auth.JWTManager) *Handler {
	return &Handler{svc: svc, jwt: jwt}
}

func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	openapi.HandlerFromMux(h, r)
	return r
}

func (h *Handler) PostDummyLogin(w http.ResponseWriter, r *http.Request) {
	var req openapi.PostDummyLoginJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	token, err := h.svc.DummyLogin(r.Context(), domain.Role(req.Role))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, token)
}

func (h *Handler) PostRegister(w http.ResponseWriter, r *http.Request) {
	var req openapi.PostRegisterJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	user, err := h.svc.Register(r.Context(), string(req.Email), req.Password, domain.Role(req.Role))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	id := uuid.MustParse(user.ID)
	resp := openapi.User{Id: (*runtime_types.UUID)(&id), Email: runtime_types.Email(user.Email), Role: openapi.UserRole(user.Role)}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) PostLogin(w http.ResponseWriter, r *http.Request) {
	var req openapi.PostLoginJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	token, err := h.svc.Login(r.Context(), string(req.Email), req.Password)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, token)
}

func (h *Handler) PostPvz(w http.ResponseWriter, r *http.Request) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	var req openapi.PostPvzJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	pvz, err := h.svc.CreatePVZ(r.Context(), role, domain.City(req.City))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	id := uuid.MustParse(pvz.ID)
	tm := pvz.RegistrationDate
	resp := openapi.PVZ{Id: (*runtime_types.UUID)(&id), RegistrationDate: &tm, City: openapi.PVZCity(pvz.City)}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) GetPvz(w http.ResponseWriter, r *http.Request, params openapi.GetPvzParams) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	page := 1
	limit := 10
	if params.Page != nil {
		page = *params.Page
	}
	if params.Limit != nil {
		limit = *params.Limit
	}
	res, err := h.svc.ListPVZReports(r.Context(), role, params.StartDate, params.EndDate, page, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	type receptionItem struct {
		Reception openapi.Reception `json:"reception"`
		Products  []openapi.Product `json:"products"`
	}
	type pvzItem struct {
		Pvz        openapi.PVZ     `json:"pvz"`
		Receptions []receptionItem `json:"receptions"`
	}

	items := make([]pvzItem, 0, len(res))
	for _, report := range res {
		pvzID := uuid.MustParse(report.PVZ.ID)
		reg := report.PVZ.RegistrationDate
		item := pvzItem{
			Pvz:        openapi.PVZ{Id: (*runtime_types.UUID)(&pvzID), RegistrationDate: &reg, City: openapi.PVZCity(report.PVZ.City)},
			Receptions: make([]receptionItem, 0, len(report.Receptions)),
		}
		for _, rec := range report.Receptions {
			recID := uuid.MustParse(rec.Reception.ID)
			pvzIDParsed := uuid.MustParse(rec.Reception.PVZID)
			r := openapi.Reception{Id: (*runtime_types.UUID)(&recID), DateTime: rec.Reception.DateTime, PvzId: runtime_types.UUID(pvzIDParsed), Status: openapi.ReceptionStatus(rec.Reception.Status)}
			products := make([]openapi.Product, 0, len(rec.Products))
			for _, pr := range rec.Products {
				prID := uuid.MustParse(pr.ID)
				rID := uuid.MustParse(pr.ReceptionID)
				dt := pr.DateTime
				products = append(products, openapi.Product{Id: (*runtime_types.UUID)(&prID), DateTime: &dt, ReceptionId: runtime_types.UUID(rID), Type: openapi.ProductType(pr.Type)})
			}
			item.Receptions = append(item.Receptions, receptionItem{Reception: r, Products: products})
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) PostReceptions(w http.ResponseWriter, r *http.Request) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	var req openapi.PostReceptionsJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	reception, err := h.svc.CreateReception(r.Context(), role, req.PvzId.String())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	resp := mapReception(reception)
	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) PostProducts(w http.ResponseWriter, r *http.Request) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	var req openapi.PostProductsJSONRequestBody
	if !decodeJSON(w, r, &req) {
		return
	}
	pr, err := h.svc.AddProduct(r.Context(), role, req.PvzId.String(), domain.ProductType(req.Type))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	prID := uuid.MustParse(pr.ID)
	recID := uuid.MustParse(pr.ReceptionID)
	dt := pr.DateTime
	resp := openapi.Product{Id: (*runtime_types.UUID)(&prID), DateTime: &dt, ReceptionId: runtime_types.UUID(recID), Type: openapi.ProductType(pr.Type)}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) PostPvzPvzIdDeleteLastProduct(w http.ResponseWriter, r *http.Request, pvzId runtime_types.UUID) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteLastProduct(r.Context(), role, pvzId.String()); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) PostPvzPvzIdCloseLastReception(w http.ResponseWriter, r *http.Request, pvzId runtime_types.UUID) {
	role, ok := h.authRole(w, r)
	if !ok {
		return
	}
	reception, err := h.svc.CloseReception(r.Context(), role, pvzId.String())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mapReception(reception))
}

func mapReception(r domain.Reception) openapi.Reception {
	recID := uuid.MustParse(r.ID)
	pvzID := uuid.MustParse(r.PVZID)
	return openapi.Reception{Id: (*runtime_types.UUID)(&recID), DateTime: r.DateTime, PvzId: runtime_types.UUID(pvzID), Status: openapi.ReceptionStatus(r.Status)}
}

func (h *Handler) authRole(w http.ResponseWriter, r *http.Request) (domain.Role, bool) {
	header := r.Header.Get("Authorization")
	if header == "" {
		writeDomainError(w, domain.ErrUnauthorized)
		return "", false
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		writeDomainError(w, domain.ErrUnauthorized)
		return "", false
	}
	_, role, err := h.jwt.Parse(parts[1])
	if err != nil {
		writeDomainError(w, domain.ErrUnauthorized)
		return "", false
	}
	return role, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		writeDomainError(w, domain.ErrBadRequest)
		return false
	}
	return true
}

func writeDomainError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	message := err.Error()
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, domain.ErrInvalidCredentials):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrUserAlreadyExists):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrReceptionNotFound), errors.Is(err, domain.ErrReceptionAlreadyOpen), errors.Is(err, domain.ErrNoProductsToDelete), errors.Is(err, domain.ErrInvalidCity), errors.Is(err, domain.ErrInvalidProductType), errors.Is(err, domain.ErrInvalidPagination), errors.Is(err, domain.ErrInvalidDateRange), errors.Is(err, domain.ErrPVZNotFound), errors.Is(err, domain.ErrBadRequest):
		status = http.StatusBadRequest
	default:
		status = http.StatusBadRequest
	}
	writeJSON(w, status, openapi.Error{Message: message})
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
