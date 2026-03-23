package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"
)

type Config struct {
	Port       int      `json:"port"`
	Timeout    string   `json:"timeout"`
	ErrorFile  string   `json:"error_file"`
	AllowedIPs []string `json:"allowed_ips"`
	Cmd        string   `json:"command"`
}

func main() {
	// 1. Cargar configuración
	configFile := flag.String("config", "config.json", "Archivo de configuracion")
	flag.Parse()
	config, err := loadConfig(*configFile)
	if err != nil {
		log.Fatalf("file: error while opening file -  %v", err)
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", config.Port))
	if err != nil {
		log.Fatal("network: error connecting - ", err)
	}
	defer listener.Close()

	fmt.Printf("network: server listening - %d\n", config.Port)

	var wg sync.WaitGroup

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Println("network: error connecting - ", err)
			continue
		}

		// Control de acceso IP (Limpieza de puerto en RemoteAddr)
		host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		if !isAllowedIP(host, config.AllowedIPs) {
			log.Printf("network: ip denied - %s", host)
			conn.Close()
			continue
		}
		log.Printf("network: ip allowed - %s", host)

		wg.Add(1)
		go func() {
			defer wg.Done()
			handleConnection(conn, config)
		}()
	}
}

func handleConnection(conn net.Conn, config Config) {
	defer conn.Close()
	// fmt.Printf("network: error connecting - %s\n", conn.RemoteAddr())

	// Manejo de timeout mediante Deadline (más eficiente que un timer externo)
	cfg_timeout, _ := time.ParseDuration(config.Timeout)

	if cfg_timeout > 0 {
		conn.SetDeadline(time.Now().Add(cfg_timeout * 2))
	}
	log.Printf("fork: process to be launched - %s", config.Cmd)

	// Ejecutar comando: usamos cat para rebotar lo que recibimos
	cmd := exec.Command("/bin/bash", "-c", config.Cmd)

	// Conectamos la entrada del comando directamente al socket
	cmd.Stdin = conn

	// Capturamos la salida
	stdout, err := cmd.Output()
	if err != nil {
		logError(fmt.Sprintf("fork: error - %v", err), config.ErrorFile)
		return
	}

	// Responder al cliente
	_, err = conn.Write(stdout)
	if err != nil {
		logError(fmt.Sprintf("socket: error - %v", err), config.ErrorFile)
		return
	}
	fmt.Printf("network: response commited - %s\n", conn.RemoteAddr())
}

func loadConfig(filename string) (Config, error) {
	var config Config
	file, err := os.Open(filename)
	if err != nil {
		return config, err
	}
	defer file.Close()

	// El Decoder de JSON puede leer directamente del archivo
	err = json.NewDecoder(file).Decode(&config)
	return config, err
}

func isAllowedIP(ip string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	} // Si está vacío, permitir todos
	for _, a := range allowed {
		if ip == a {
			return true
		}
	}
	return false
}

func logError(msg string, filename string) {
	log.Println(msg)
	if filename == "" {
		return
	}
	// Abrir archivo en modo Append (añadir al final)
	f, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("No se pudo escribir en archivo de log: %v", err)
		return
	}
	defer f.Close()
	f.WriteString(fmt.Sprintf("%s: %s\n", time.Now().Format(time.RFC3339), msg))
}
