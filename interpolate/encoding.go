package interpolate

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
)

func rawBytes(v interface{}) []byte {
	switch value := v.(type) {
	case []byte:
		return value

	case string:
		return []byte(value)

	default:
		return []byte(strval(v))
	}
}

func base64encode(v interface{}) string {
	return base64.StdEncoding.EncodeToString(rawBytes(v))
}

func base64decode(v interface{}) string {
	data, err := base64.StdEncoding.DecodeString(string(rawBytes(v)))
	if err != nil {
		return err.Error()
	}

	return string(data)
}

func gzipBytes(v interface{}) []byte {
	var out bytes.Buffer

	writer := gzip.NewWriter(&out)

	if _, err := writer.Write(rawBytes(v)); err != nil {
		return []byte(err.Error())
	}

	if err := writer.Close(); err != nil {
		return []byte(err.Error())
	}

	return out.Bytes()
}

func gunzipText(v interface{}) string {
	reader, err := gzip.NewReader(bytes.NewReader(rawBytes(v)))
	if err != nil {
		return err.Error()
	}

	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return err.Error()
	}

	return string(data)
}
