package main

import (
	"fmt"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"os"
	"path/filepath"
)

func windowsResources(arch, appVersion string) (func(), error) {
	input, err := os.Open("branding/app.ico")
	if err != nil {
		return nil, err
	}
	defer input.Close()
	icon, err := winres.LoadICO(input)
	if err != nil {
		return nil, err
	}
	rs := winres.ResourceSet{}
	if err = rs.SetIcon(winres.ID(1), icon); err != nil {
		return nil, err
	}
	info := version.Info{}
	info.SetFileVersion(bundleVersion(appVersion))
	info.SetProductVersion(bundleVersion(appVersion))
	info.Set(version.LangNeutral, version.ProductName, "科拓酒店停车台账助手")
	info.Set(version.LangNeutral, version.FileDescription, "科拓酒店停车台账助手")
	info.Set(version.LangNeutral, version.CompanyName, "Siem")
	info.Set(version.LangNeutral, version.LegalCopyright, "Siem <yan@zhiming.xyz>")
	rs.SetVersionInfo(info)
	// Common Controls v6 gives the Win32 controls their modern themed look;
	// without this manifest buttons and checkboxes render in the legacy style.
	rs.SetManifest(winres.AppManifest{
		Description:         "科拓酒店停车台账助手",
		Compatibility:       winres.Win10AndAbove,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
	})
	file := filepath.Join("cmd", "parking-ledger", "rsrc_windows_"+arch+".syso")
	output, err := os.Create(file)
	if err != nil {
		return nil, err
	}
	target := winres.ArchAMD64
	if arch == "arm64" {
		target = winres.ArchARM64
	}
	err = rs.WriteObject(output, target)
	closeErr := output.Close()
	if err == nil {
		err = closeErr
	}
	cleanup := func() { _ = os.Remove(file) }
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("Windows icon resource: %w", err)
	}
	return cleanup, nil
}
