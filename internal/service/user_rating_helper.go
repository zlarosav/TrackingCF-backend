package service

import "context"

func (s *UserService) SaveRatingHistory(ctx context.Context, userID int, history any) error {
	return s.userRepo.UpdateRatingHistory(ctx, userID, history)
}
