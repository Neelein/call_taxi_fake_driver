package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"googlemaps.github.io/maps"
)

type Server struct {
	Addr string
}

var Drivers map[int]*Driver = make(map[int]*Driver)
var UpdateDriverChan = make(chan *Driver, 10)
var SendLocationChan = make(chan *Driver, 10)
var routes Routes

func CreateServer() *Server {
	return &Server{
		Addr: os.Getenv("ADDR"),
	}
}

func (s *Server) Start() error {
	openRoutesFile()
	listener, err := net.Listen("tcp", os.Getenv("ADDR"))

	if err != nil {
		return err
	}

	fmt.Println("server is start: ", os.Getenv("ADDR"))
	defer listener.Close()
	go func() {
		for {
			conn, _ := listener.Accept()
			go handleConnect(conn)
		}
	}()
	go updateDriverLocation()
	for {
		select {
		case driver := <-UpdateDriverChan:
			if _, ok := Drivers[driver.ID]; ok {
				if driver.Status == DRVER_OFF {
					Drivers[driver.ID].mu.Lock()
					Drivers[driver.ID].Lat = 0.00
					Drivers[driver.ID].Lng = 0.00
					Drivers[driver.ID].Status = DRVER_OFF
					Drivers[driver.ID].mu.Unlock()
				} else {
					BindingNewDriverTask(driver)
				}
			} else {
				Drivers[driver.ID] = driver
			}
		case driver := <-SendLocationChan:
			sendLocation(driver)
		}
	}
}

func sendLocation(driver *Driver) {
	driverLocation := &DriverLocation{}
	driverLocation.ID = driver.ID
	driverLocation.Lat = driver.Lat
	driverLocation.Lng = driver.Lng
	driverLocation.WorkRoute = driver.WorkRoute
	driverLocation.Status = driver.Status
	driverLocation.Task = driver.Task
	driverLocation.OrderId = driver.OrderId
	driverLocation.CusId = driver.CusId
	driverLocation.Count = driver.Count
	jsonData, err := json.Marshal(driverLocation)

	res, err := http.Post(os.Getenv("UPDATELOCATION"), "application/json", bytes.NewBuffer(jsonData))

	if err != nil {
		fmt.Println("post data fail", err)
	}
	defer res.Body.Close()

	if driver.Status == DRVER_OFF {
		delete(Drivers, driver.ID)
	}
}

func handleConnect(conn net.Conn) {
	defer conn.Close()
	decoder := json.NewDecoder(conn)
	driver := &Driver{}
	if err := decoder.Decode(driver); err != nil {
		if err == io.EOF {
			log.Println("connet break")
		} else {
			log.Println("read data fail", err)
		}
		return
	}
	if driver.Status == DRIVER_BUSY {
		driver.Task = DRVER_TASK_PICK_UP
	}

	UpdateDriverChan <- driver
}

func openRoutesFile() {
	file, _ := os.Open("routedata.json")
	decoder := json.NewDecoder(file)
	_, _ = decoder.Token()
	for decoder.More() {
		var route Location
		if err := decoder.Decode(&route); err != nil {
			log.Println(err)
			break
		}
		routes.Routes = append(routes.Routes, route)
	}
	file.Close()
}

func updateDriverLocation() {
	ticket := time.NewTicker(100 * time.Millisecond)
	for range ticket.C {
		for _, driver := range Drivers {
			currentDriver := Drivers[driver.ID]
			go updateDriver(currentDriver)
		}
	}
}

func getRoute(driver *Driver) error {
	c, err := maps.NewClient(maps.WithAPIKey(os.Getenv("GOOGLEMAPAPIKEY")))
	if err != nil {
		log.Printf("connet google api fial %v :", err)
		return err
	}
	var r *maps.DirectionsRequest
	switch driver.Task {
	case DRVER_TASK_PICK_UP:
		origin := fmt.Sprintf("%s,%s", strconv.FormatFloat(driver.Lat, 'f', -1, 64), strconv.FormatFloat(driver.Lng, 'f', -1, 64))
		destination := fmt.Sprintf("%s,%s", strconv.FormatFloat(driver.CusDeparture_Lat, 'f', -1, 64), strconv.FormatFloat(driver.CusDeparture_Lng, 'f', -1, 64))
		r = &maps.DirectionsRequest{
			Origin:      origin,
			Destination: destination,
			Mode:        maps.TravelModeDriving,
			Language:    "zh-tw",
		}
	case DRVER_TASK_SEND:
		origin := fmt.Sprintf("%s,%s", strconv.FormatFloat(driver.CusDeparture_Lat, 'f', -1, 64), strconv.FormatFloat(driver.CusDeparture_Lng, 'f', -1, 64))
		destination := fmt.Sprintf("%s,%s", strconv.FormatFloat(driver.CusDestination_Lat, 'f', -1, 64), strconv.FormatFloat(driver.CusDestination_Lng, 'f', -1, 64))
		r = &maps.DirectionsRequest{
			Origin:      origin,
			Destination: destination,
			Mode:        maps.TravelModeDriving,
			Language:    "zh-tw",
		}
	default:
		return nil
	}

	driver.WorkRows = []*WorkRow{}
	driver.WorkRoute = []*WorkRoute{}
	routes, _, err := c.Directions(context.Background(), r)
	if err != nil {
		log.Printf("error: %v", err)
		return err
	}

	for _, step := range routes[0].Legs[0].Steps {
		route, _ := maps.DecodePolyline(step.Polyline.Points)
		bytes, _ := json.Marshal(route)
		row := []*WorkRow{}
		json.Unmarshal(bytes, &row)
		driver.WorkRows = append(driver.WorkRows, row...)
		routeString := WorkRoute{
			RouteString: step.Polyline.Points,
			NodeStep:    len(route),
		}
		driver.WorkRoute = append(driver.WorkRoute, &routeString)
	}

	return nil
}

func updateDriver(driver *Driver) {
	if driver.PasueMark {
		return
	}
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if driver.Status != DRVER_OFF {
		if driver.Status == DRIVER_BUSY && (driver.Task != "" && driver.Task != DRIVER_TASK_FINISH) {
			len := len(driver.WorkRows)
			if len == driver.Count && driver.Task == DRVER_TASK_PICK_UP {
				driver.Task = DRVER_TASK_SEND
				driver.Count = 0
				driver.RCount = 0
				getRoute(driver)
				driver.PasueMark = true
				go func(river *Driver) {
					time.Sleep(2 * time.Second)
					driver.PasueMark = false
				}(driver)
				return
			}

			if len == driver.Count && driver.Task == DRVER_TASK_SEND {
				driver.Task = DRIVER_TASK_FINISH
				driver.Count = 0
				driver.RCount = 0
				driver.Back = false
				driver.PasueMark = false
				driver.WorkRoute = []*WorkRoute{}
				driver.WorkRows = []*WorkRow{}
				return
			}

			lat := driver.WorkRows[driver.Count].Lat
			driver.Lat = lat

			lng := driver.WorkRows[driver.Count].Lng
			driver.Lng = lng

			if driver.WorkRoute[driver.RCount].NodeStep%(driver.Count+1) == 0 {
				driver.RCount++
			}

			driver.Count++
		} else {
			driver.WorkRoute = []*WorkRoute{}
			routeIndex := driver.Route - 1
			len := len(routes.Routes[routeIndex].Rows)

			switch driver.Count {
			case len - 1:
				driver.Back = true
			case 0:
				driver.Back = false
			default:
			}

			if driver.Back {
				driver.Count--
			} else {
				driver.Count++
			}

			lat, _ := strconv.ParseFloat(routes.Routes[routeIndex].Rows[driver.Count].Lat, 64)
			driver.Lat = lat

			lng, _ := strconv.ParseFloat(routes.Routes[routeIndex].Rows[driver.Count].Lng, 64)
			driver.Lng = lng
		}
	}
	SendLocationChan <- driver
}

func BindingNewDriverTask(driver *Driver) {
	Drivers[driver.ID].mu.Lock()
	Drivers[driver.ID].ID = driver.ID
	Drivers[driver.ID].Status = driver.Status
	Drivers[driver.ID].CusDeparture_Lat = driver.CusDeparture_Lat
	Drivers[driver.ID].CusDeparture_Lng = driver.CusDeparture_Lng
	Drivers[driver.ID].CusDestination_Lat = driver.CusDestination_Lat
	Drivers[driver.ID].CusDestination_Lng = driver.CusDestination_Lng
	Drivers[driver.ID].OrderId = driver.OrderId
	Drivers[driver.ID].Count = driver.Count
	Drivers[driver.ID].RCount = driver.RCount
	Drivers[driver.ID].Back = driver.Back
	Drivers[driver.ID].Task = driver.Task
	Drivers[driver.ID].CusId = driver.CusId
	getRoute(Drivers[driver.ID])
	Drivers[driver.ID].mu.Unlock()
}
