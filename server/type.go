package server

import "sync"

type Routes struct {
	Routes []Location
}

type Location struct {
	Route int    `json:"route"`
	Type  string `json:"type"`
	Rows  []Row  `json:"rows"`
}

type Row struct {
	Lat string `json:"lat"`
	Lng string `json:"lng"`
}

type WorkRow struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type WorkRoute struct {
	RouteString string `json:"routeString"`
	NodeStep    int    `json:"nodeStep"`
}

type Driver struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	Route              int     `json:"route"`
	Status             string  `json:"status"`
	Lat                float64 `json:"lat"`
	Lng                float64 `json:"lng"`
	CusDeparture_Lat   float64 `json:"cusdeparture_lat"`
	CusDeparture_Lng   float64 `json:"cusdeparture_lng"`
	CusDestination_Lat float64 `json:"cusdestination_lat"`
	CusDestination_Lng float64 `json:"cusdestination_lng"`
	OrderId            int     `json:"OrderId"`
	CusId              int     `json:"cusId"`
	Count              int
	RCount             int //Route string Count
	Back               bool
	Task               string
	WorkRoute          []*WorkRoute
	WorkRows           []*WorkRow
	mu                 sync.Mutex
	PasueMark          bool
}

type DriverLocation struct {
	ID        int          `json:"id"`
	Lat       float64      `json:"lat"`
	Lng       float64      `json:"lng"`
	WorkRoute []*WorkRoute `json:"workroute"`
	Status    string       `json:"status"`
	Task      string       `json:"task"`
	OrderId   int          `json:"OrderId"`
	CusId     int          `json:"cusId"`
	Count     int          `json:"count"`
}
