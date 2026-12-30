package gpu

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func loadVulkan() error {
	// Restrict unqualified DLL loads in this process to the system directory.
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		return err
	}
	_, err := windows.LoadLibraryEx("vulkan-1.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return fmt.Errorf("Vulkan runtime unavailable, check your graphics driver: %w", err)
	}
	return nil
}
