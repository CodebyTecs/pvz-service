package grpctransport

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/tecs/pvz-service/internal/service"
	pb "github.com/tecs/pvz-service/internal/transport/grpc/pvzv1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	pb.UnimplementedPVZServiceServer
	svc *service.Service
}

func NewServer(svc *service.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) GetPVZList(ctx context.Context, _ *pb.GetPVZListRequest) (*pb.GetPVZListResponse, error) {
	list, err := s.svc.ListPVZ(ctx)
	if err != nil {
		return nil, err
	}
	resp := &pb.GetPVZListResponse{Pvzs: make([]*pb.PVZ, 0, len(list))}
	for _, p := range list {
		if _, err = uuid.Parse(p.ID); err != nil {
			continue
		}
		ts := p.RegistrationDate
		if ts.IsZero() {
			ts = time.Now().UTC()
		}
		resp.Pvzs = append(resp.Pvzs, &pb.PVZ{
			Id:               p.ID,
			RegistrationDate: timestamppb.New(ts),
			City:             string(p.City),
		})
	}
	return resp, nil
}
