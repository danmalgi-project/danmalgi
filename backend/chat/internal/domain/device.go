package domain

import "encoding/json"

type Device struct {
	UserId   int64
	DeviceId string
	FcmToken *string
}

func (d *Device) UnmarshalBinary(data []byte) error {
	return json.Unmarshal(data, d)
}

func (d *Device) MarshalBinary() ([]byte, error) {
	return json.Marshal(d)
}
