// Copyright 2026 OVGU Magdeburg
// SPDX-License-Identifier: Apache-2.0

package environment

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/netsys-lab/scion-orchestrator/pkg/fileops"
)

type InstallSetup struct {
	ISDAs              string `json:"isdAs"`
	InstallDir         string `json:"installDir"`
	DeployBorderRouter bool   `json:"deployBorderRouter"`
	BorderRouterAddr   string `json:"borderRouterAddr"`
	DeployControl      bool   `json:"deployControl"`
	ControlAddr        string `json:"controlAddr"`
	AdminUsername      string `json:"adminUsername"`
	AdminPassword      string `json:"adminPassword"`
}

var HostEnv *HostEnvironment

type HostEnvironment struct {
	BasePath          string
	ConfigPath        string
	DaemonConfigPath  string
	ControlConfigPath string
	RouterConfigPath  string
	DatabasePath      string
	TmpConfigPath     string
	LogPath           string
	BinaryPath        string
	ServicePath       string
}

func (endhostEnv *HostEnvironment) SetConfigPath(path string) {
	endhostEnv.ConfigPath = path
	endhostEnv.BasePath = path
	endhostEnv.ConfigPath = path
	endhostEnv.DaemonConfigPath = path
	endhostEnv.ControlConfigPath = path
	endhostEnv.RouterConfigPath = path
	endhostEnv.DatabasePath = filepath.Join(path, "database")
	endhostEnv.TmpConfigPath = filepath.Join(path, "tmp")
	endhostEnv.LogPath = filepath.Join(path, "logs")
}

func (endhostEnv *HostEnvironment) ChangeToStandalone() {
	dir, _ := os.Getwd()
	dir = filepath.Join(dir, "config")

	// Check if dir exists
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		log.Println("[ChangeToStandalone] Directory does not exist, creating ", dir)
		err := os.MkdirAll(dir, 0777)
		if err != nil {
			log.Fatal(err)
		}
	}

	endhostEnv.BasePath = dir
	endhostEnv.ConfigPath = dir
	endhostEnv.DaemonConfigPath = dir
	endhostEnv.ControlConfigPath = dir
	endhostEnv.RouterConfigPath = dir
	endhostEnv.DatabasePath = filepath.Join(dir, "database")
	endhostEnv.TmpConfigPath = filepath.Join(dir, "tmp")
	endhostEnv.LogPath = filepath.Join(dir, "logs")
}

func (endhostEnv *HostEnvironment) installBinaries() error {
	workDir, err := os.Getwd()
	if err != nil {
		return err
	}

	binPath := endhostEnv.BinaryPath

	// TODO: Windows and MacOS Support!
	switch runtime.GOOS {
	case "linux":
		break
	case "darwin":
		binPath = "/usr/local/bin"
		break
	}

	switch runtime.GOOS {
	case "linux":
		log.Println("[Install] Copying binaries to ", binPath)
		err := fileops.CopyFile(filepath.Join(binPath, "scion-orchestrator"), filepath.Join(workDir, "scion-orchestrator"))
		if err != nil {
			return err
		}

		// Make files executable
		err = os.Chmod(filepath.Join(binPath, "scion-orchestrator"), 0755)
		if err != nil {
			return err
		}

		files, err := fileops.ListFilesByPrefixAndSuffix(filepath.Join(workDir, "bin"), "", "")
		if err != nil {
			return err
		}
		binaries := []string{}
		for _, file := range files {
			binaries = append(binaries, filepath.Base(file))
		}
		// binaries := []string{"scion", "control", "router", "dispatcher", "gateway", "daemon"}
		for _, binary := range binaries {
			log.Println("[Install] Copy binary ", filepath.Join(workDir, "bin", binary), "to ", filepath.Join(binPath, binary))
			err = fileops.CopyFile(filepath.Join(binPath, binary), filepath.Join(workDir, "bin", binary))
			if err != nil {
				return err
			}
			err = os.Chmod(filepath.Join(binPath, binary), 0755)
			if err != nil {
				return err
			}
		}

	case "darwin":
		log.Println("[Install] Copying binaries to ", binPath)
		err := fileops.CopyFile(filepath.Join(binPath, "scion-orchestrator"), filepath.Join(workDir, "scion-orchestrator"))
		if err != nil {
			return err
		}

		// Make files executable
		err = os.Chmod(filepath.Join(binPath, "scion-orchestrator"), 0755)
		if err != nil {
			return err
		}

		files, err := fileops.ListFilesByPrefixAndSuffix(filepath.Join(workDir, "bin"), "", "")
		if err != nil {
			return err
		}
		binaries := []string{}
		for _, file := range files {
			binaries = append(binaries, filepath.Base(file))
		}
		// binaries := []string{"scion", "control", "router", "dispatcher", "gateway", "daemon"}
		for _, binary := range binaries {
			log.Println("[Install] Copy binary ", filepath.Join(workDir, "bin", binary), "to ", filepath.Join(binPath, binary))
			err = fileops.CopyFile(filepath.Join(binPath, binary), filepath.Join(workDir, "bin", binary))
			if err != nil {
				return err
			}
			err = os.Chmod(filepath.Join(binPath, binary), 0755)
			if err != nil {
				return err
			}
		}
		// return installMacService(serviceName, binaryPath, configPath)
	case "windows":
		// TODO: Since there is no bin folder in Windows, copy the files to a folder and add it to PATH
		// https://stackoverflow.com/questions/44272416/how-to-add-a-folder-to-path-environment-variable-in-windows-10-with-screensho
		return fmt.Errorf("Windows is not supported yet")
		// return installWindowsService(serviceName, binaryPath, configPath)
	default:
		return fmt.Errorf("unsupported platform")
	}

	return nil
}

// runtimeDirectoryChown allows ownership changes to be tested without root.
var runtimeDirectoryChown = os.Chown

// createRuntimeDirectories prepares database and log directories.
// Existing directories and their ownership are preserved.
func (endhostEnv *HostEnvironment) createRuntimeDirectories() error {
	systemInstall := runtime.GOOS == "linux" &&
		filepath.Clean(endhostEnv.DatabasePath) == "/var/lib/scion" &&
		filepath.Clean(endhostEnv.LogPath) == "/var/log/scion"

	uid, gid := -1, -1

	if systemInstall {
		account, err := user.Lookup("scion")
		if err != nil {
			return fmt.Errorf("SCION service account missing: %w", err)
		}

		uid, err = strconv.Atoi(account.Uid)
		if err != nil {
			return fmt.Errorf("invalid SCION UID: %w", err)
		}

		gid, err = strconv.Atoi(account.Gid)
		if err != nil {
			return fmt.Errorf("invalid SCION GID: %w", err)
		}
	}

	for _, dir := range []string{
		endhostEnv.DatabasePath,
		endhostEnv.LogPath,
	} {
		mode := os.FileMode(0755)
		if systemInstall {
			mode = 0750
		}

		if err := prepareRuntimeDirectory(dir, mode, systemInstall, uid, gid); err != nil {
			return err
		}
	}

	return nil
}

// prepareRuntimeDirectory creates a missing directory and optionally sets ownership.
// Existing directories and their contents are left unchanged.
func prepareRuntimeDirectory(dir string, mode os.FileMode, setOwner bool, uid, gid int) error {
	if dir == "" {
		return fmt.Errorf("runtime directory path is empty")
	}

	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("runtime path %s is not a directory", dir)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("inspect runtime directory %s: %w", dir, err)
	}

	if err := os.MkdirAll(dir, mode); err != nil {
		return fmt.Errorf("create runtime directory %s: %w", dir, err)
	}

	if setOwner {
		if err := runtimeDirectoryChown(dir, uid, gid); err != nil {
			return fmt.Errorf("set ownership of %s: %w", dir, err)
		}
	}

	return nil
}

func (endhostEnv *HostEnvironment) Install(setup *InstallSetup) error {
	if err := os.MkdirAll(endhostEnv.BasePath, 0755); err != nil {
		return fmt.Errorf("create base directory: %w", err)
	}

	if err := endhostEnv.createRuntimeDirectories(); err != nil {
		return err
	}

	err := endhostEnv.installBinaries()
	if err != nil {
		return err
	}

	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	cryptoAsDir := filepath.Join(endhostEnv.ConfigPath, "crypto", "as")
	if _, err := os.Stat(cryptoAsDir); os.IsNotExist(err) {
		err = os.MkdirAll(cryptoAsDir, 0700)
		if err != nil {
			return err
		}
	}

	localConfigFolder := filepath.Join(wd, "config")
	destSciondFile := filepath.Join(endhostEnv.ConfigPath, "sciond.toml")
	destDispatcherFile := filepath.Join(endhostEnv.ConfigPath, "dispatcher.toml")
	destScionASFile := filepath.Join(endhostEnv.ConfigPath, "scion-orchestrator.toml")
	destScionTopoFile := filepath.Join(endhostEnv.ConfigPath, "topology.json")

	keysFolder := filepath.Join(endhostEnv.ConfigPath, "keys")

	if _, err := os.Stat(keysFolder); os.IsNotExist(err) {
		err = os.MkdirAll(keysFolder, 0700)
		if err != nil {
			return err
		}
	}

	destMasterKey0File := filepath.Join(keysFolder, "master0.key")
	destMasterKey1File := filepath.Join(keysFolder, "master1.key")

	if _, err := os.Stat(destMasterKey0File); os.IsNotExist(err) {
		log.Println("[Install] Generating master keys...")
		randomBytes := make([]byte, 16)
		_, err = rand.Read(randomBytes)
		if err != nil {
			return err
		}
		masterKey := base64.StdEncoding.EncodeToString(randomBytes)

		key1File, err := os.OpenFile(destMasterKey0File, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		defer key1File.Close()

		_, err = io.WriteString(key1File, masterKey)
		if err != nil {
			return err
		}

		key2File, err := os.OpenFile(destMasterKey1File, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}

		_, err = io.WriteString(key2File, masterKey)
		if err != nil {
			return err
		}
		log.Println("[Install] Generated master keys")
	}

	localBorderRouterConfigFiles, err := fileops.ListFilesByPrefixAndSuffix(localConfigFolder, "br-", ".toml")
	if err != nil {
		return err
	}
	localControlConfigs, err := fileops.ListFilesByPrefixAndSuffix(localConfigFolder, "cs-", ".toml")
	if err != nil {
		return err
	}

	log.Println("[Install] Copying config folder from ", localConfigFolder, " to ", endhostEnv.ConfigPath)
	err = fileops.CopyDir(localConfigFolder, endhostEnv.ConfigPath)
	if err != nil {
		return err
	}

	files := []string{destSciondFile, destScionASFile, destScionTopoFile, destDispatcherFile}

	for _, file := range localBorderRouterConfigFiles {
		correctFile := strings.ReplaceAll(file, fileops.AppendPathSeperatorIfMissing(localConfigFolder), endhostEnv.ConfigPath)
		files = append(files, correctFile)
	}

	for _, file := range localControlConfigs {
		correctFile := strings.ReplaceAll(file, fileops.AppendPathSeperatorIfMissing(localConfigFolder), endhostEnv.ConfigPath)
		files = append(files, correctFile)
	}

	for _, file := range files {
		log.Println("[Install] Configuring ", file, "...")
		err = fileops.ReplaceStringInFile(file, "{configDir}", endhostEnv.ConfigPath)
		if err != nil {
			return errors.New("Failed to configure configDir in " + file + ": " + err.Error())
		}

		err = fileops.ReplaceStringInFile(file, "{databaseDir}", endhostEnv.DatabasePath)
		if err != nil {
			return errors.New("Failed to configure databaseDir config in " + file + ": " + err.Error())
		}

		if setup != nil {

			err = fileops.ReplaceStringInFile(file, "{isdAs}", setup.ISDAs)
			if err != nil {
				return errors.New("Failed to configure isdAs in " + file + ": " + err.Error())
			}

			if setup.DeployBorderRouter && setup.BorderRouterAddr != "" {
				err = fileops.ReplaceStringInFile(file, "{brInternalAddr}", setup.BorderRouterAddr)
				if err != nil {
					return errors.New("Failed to configure brInternalAddr in " + file + ": " + err.Error())
				}
			}

			if setup.DeployControl && setup.ControlAddr != "" {
				err = fileops.ReplaceStringInFile(file, "{csApiAddr}", setup.ControlAddr)
				if err != nil {
					return errors.New("Failed to configure csApiAddr in " + file + ": " + err.Error())
				}
			}
		}

		err = fileops.ReplaceSingleBackslashWithDouble(file)
		if err != nil {
			log.Fatal(err)
		}
		log.Println("[Install] Configured ", file)
	}
	return nil

}
