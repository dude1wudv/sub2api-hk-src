package supportticket

import "os"

func Enabled() bool {
	return os.Getenv("SUPPORT_TICKETS_ENABLED") == "true"
}
