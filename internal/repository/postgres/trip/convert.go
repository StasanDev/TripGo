package repository

import (
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	"github.com/StasanDev/avitoLabs/internal/model"
)

func scanTrip(row pgx.Row) (trip.Trip, error) {
	var tripOut trip.Trip
	err := row.Scan(&tripOut.ID, &tripOut.UserID, &tripOut.DriverID,
		&tripOut.StartPoint.Latitude, &tripOut.StartPoint.Longitude,
		&tripOut.EndPoint.Latitude, &tripOut.EndPoint.Longitude,
		&tripOut.Price, &tripOut.Status, &tripOut.StartedAt, &tripOut.FinishedAt, &tripOut.LastPositionAt)
	if err != nil {
		return trip.Trip{}, fmt.Errorf("scan trip: %w", err)
	}
	return tripOut, nil
}

func scanStaleTripList(rows pgx.Rows) ([]model.StaleTrip, error) {
	list := make([]model.StaleTrip, 0)
	for rows.Next() {
		var s model.StaleTrip
		err := rows.Scan(&s.TripID, &s.DriverID, &s.LastActivityAt)
		if err != nil {
			return nil, fmt.Errorf("scan stale trip: %w", err)
		}
		list = append(list, s)
	}
	return list, rows.Err()
}
