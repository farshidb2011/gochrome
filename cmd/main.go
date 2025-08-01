package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/devices"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Configuration struct for iPhone emulation settings
type iPhoneConfig struct {
	Width        int
	Height       int
	UserAgent    string
	DeviceName   string
	PixelRatio   float64
	Mobile       bool
	TouchEnabled bool
}

// Predefined iPhone configurations
var iPhoneConfigs = map[string]iPhoneConfig{
	"iphone12": {
		Width:        390,
		Height:       844,
		UserAgent:    "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1",
		DeviceName:   "iPhone 12",
		PixelRatio:   3.0,
		Mobile:       true,
		TouchEnabled: true,
	},
	"iphone13": {
		Width:        390,
		Height:       844,
		UserAgent:    "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
		DeviceName:   "iPhone 13",
		PixelRatio:   3.0,
		Mobile:       true,
		TouchEnabled: true,
	},
	"iphone14": {
		Width:        390,
		Height:       844,
		UserAgent:    "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Mobile/15E148 Safari/604.1",
		DeviceName:   "iPhone 14",
		PixelRatio:   4.0,
		Mobile:       true,
		TouchEnabled: true,
	},
	"iphonex": {
		Width:        375,
		Height:       812,
		UserAgent:    "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1",
		DeviceName:   "iPhone X",
		PixelRatio:   3.0,
		Mobile:       true,
		TouchEnabled: true,
	},
}

type BrowserEmulator struct {
	browser *rod.Browser
	page    *rod.Page
	config  iPhoneConfig
	ctx     context.Context
	cancel  context.CancelFunc
}

func NewBrowserEmulator(deviceType string) (*BrowserEmulator, error) {
	config, exists := iPhoneConfigs[deviceType]
	if !exists {
		return nil, fmt.Errorf("device type '%s' not supported", deviceType)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &BrowserEmulator{
		config: config,
		ctx:    ctx,
		cancel: cancel,
	}, nil
}

func (be *BrowserEmulator) Launch() error {
	// Launch browser with optimized flags
	u := launcher.New().
		Headless(false).
		Leakless(true).
		Set("disable-blink-features", "AutomationControlled").
		Set("disable-features", "VizDisplayCompositor").
		Set("disable-dev-shm-usage").
		Set("no-sandbox").
		Set("disable-web-security").
		Set("disable-features", "site-per-process").
		Set("window-size", fmt.Sprintf("%d,%d", be.config.Width+50, be.config.Height+100))

	browserURL, err := u.Launch()
	if err != nil {
		return fmt.Errorf("failed to launch browser: %w", err)
	}

	// Connect to browser
	be.browser = rod.New().ControlURL(browserURL)
	if err := be.browser.Connect(); err != nil {
		return fmt.Errorf("failed to connect to browser: %w", err)
	}

	// Create new page
	be.page, err = be.browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}

	return nil
}

func (be *BrowserEmulator) ConfigureDevice() error {
	// Set viewport
	if err := be.page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:             be.config.Width,
		Height:            be.config.Height,
		DeviceScaleFactor: be.config.PixelRatio,
		Mobile:            be.config.Mobile,
	}); err != nil {
		return fmt.Errorf("failed to set viewport: %w", err)
	}

	// Set user agent
	if err := be.page.SetUserAgent(&proto.NetworkSetUserAgentOverride{
		UserAgent: be.config.UserAgent,
	}); err != nil {
		return fmt.Errorf("failed to set user agent: %w", err)
	}

	// Enable touch events
	if err := be.page.Emulate(devices.IPhone6or7or8); err != nil {
		log.Printf("Warning: failed to enable touch emulation: %v", err)
	}

	// Set timezone to mimic iPhone
	_, err := be.page.Eval(`() => {
		// Override timezone
		const originalDateTimeFormat = Intl.DateTimeFormat;
		Intl.DateTimeFormat = function(...args) {
			if (args.length === 0 || !args[1] || !args[1].timeZone) {
				args[1] = args[1] || {};
				args[1].timeZone = 'America/New_York';
			}
			return new originalDateTimeFormat(...args);
		};

		// Override geolocation if needed
		if (navigator.geolocation) {
			const originalGetCurrentPosition = navigator.geolocation.getCurrentPosition;
			navigator.geolocation.getCurrentPosition = function(success, error, options) {
				// Simulate iPhone location behavior
				success({
					coords: {
						latitude: 37.7749,
						longitude: -122.4194,
						accuracy: 10
					}
				});
			};
		}
	}`)
	if err != nil {
		log.Printf("Warning: failed to set timezone and geolocation: %v", err)
	}

	// Remove webdriver traces
	_, err = be.page.Eval(`() => {
		// Remove webdriver property
		delete navigator.__proto__.webdriver;

		// Override plugins
		Object.defineProperty(navigator, 'plugins', {
			get: () => [1, 2, 3, 4, 5]
		});

		// Override languages
		Object.defineProperty(navigator, 'languages', {
			get: () => ['en-US', 'en']
		});

		// Override platform
		Object.defineProperty(navigator, 'platform', {
			get: () => 'iPhone'
		});
	}`)
	if err != nil {
		log.Printf("Warning: failed to remove webdriver traces: %v", err)
	}

	return nil
}

func (be *BrowserEmulator) Navigate(url string) error {
	log.Printf("Navigating to: %s with device: %s", url, be.config.DeviceName)

	// Navigate with timeout
	ctx, cancel := context.WithTimeout(be.ctx, 30*time.Second)
	defer cancel()

	if err := be.page.Context(ctx).Navigate(url); err != nil {
		return fmt.Errorf("failed to navigate to %s: %w", url, err)
	}

	// Wait for page to load
	if err := be.page.WaitLoad(); err != nil {
		return fmt.Errorf("failed to wait for page load: %w", err)
	}

	log.Printf("Successfully loaded page: %s", url)
	return nil
}

func (be *BrowserEmulator) InjectMobileSpecificScripts() error {
	// Inject scripts to better mimic mobile behavior
	_, err := be.page.Eval(`() => {
		// Add touch event simulation helpers
		window.simulateTouch = function(element, eventType) {
			const touch = new Touch({
				identifier: Date.now(),
				target: element,
				clientX: element.getBoundingClientRect().left + element.offsetWidth / 2,
				clientY: element.getBoundingClientRect().top + element.offsetHeight / 2,
				radiusX: 2.5,
				radiusY: 2.5,
				rotationAngle: 10,
				force: 0.5,
			});

			const touchEvent = new TouchEvent(eventType, {
				cancelable: true,
				bubbles: true,
				touches: [touch],
				targetTouches: [],
				changedTouches: [touch],
				shiftKey: true,
			});

			element.dispatchEvent(touchEvent);
		};

		// Override screen properties
		Object.defineProperty(screen, 'width', { get: () => ` + fmt.Sprintf("%d", be.config.Width) + ` });
		Object.defineProperty(screen, 'height', { get: () => ` + fmt.Sprintf("%d", be.config.Height) + ` });
		Object.defineProperty(screen, 'availWidth', { get: () => ` + fmt.Sprintf("%d", be.config.Width) + ` });
		Object.defineProperty(screen, 'availHeight', { get: () => ` + fmt.Sprintf("%d", be.config.Height) + ` });

		// Add iOS specific properties
		window.DeviceOrientationEvent = window.DeviceOrientationEvent || function() {};
		window.DeviceMotionEvent = window.DeviceMotionEvent || function() {};

		console.log('iPhone emulation scripts injected successfully');
	}`)
	return err
}

func (be *BrowserEmulator) EnableDebugging() {
	// Log network requests
	go be.page.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		log.Printf("Request: %s %s", e.Request.Method, e.Request.URL)
	})()

	// Log console messages
	go be.page.EachEvent(func(e *proto.RuntimeConsoleAPICalled) {
		args := make([]interface{}, len(e.Args))
		for i, arg := range e.Args {
			args[i] = arg.Value
		}
		log.Printf("Console [%s]: %v", e.Type, args)
	})()
}

func (be *BrowserEmulator) Close() error {
	if be.cancel != nil {
		be.cancel()
	}
	if be.browser != nil {
		return be.browser.Close()
	}
	return nil
}

func (be *BrowserEmulator) Wait() {
	// Wait for interrupt signal
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	log.Printf("Browser is running. Device: %s (%dx%d)",
		be.config.DeviceName, be.config.Width, be.config.Height)
	log.Println("Press Ctrl+C to exit...")

	<-c
	log.Println("Shutting down...")
}

func main() {
	// You can change device type here: iphone12, iphone13, iphone14, iphonex
	deviceType := "iphone14"

	// Create emulator
	emulator, err := NewBrowserEmulator(deviceType)
	if err != nil {
		log.Fatalf("Failed to create emulator: %v", err)
	}
	defer emulator.Close()

	// Launch browser
	if err := emulator.Launch(); err != nil {
		log.Fatalf("Failed to launch browser: %v", err)
	}

	// Configure device emulation
	if err := emulator.ConfigureDevice(); err != nil {
		log.Fatalf("Failed to configure device: %v", err)
	}

	// Enable debugging (optional)
	emulator.EnableDebugging()

	// Navigate to target URL
	if err := emulator.Navigate("https://google.com/"); err != nil {
		log.Fatalf("Failed to navigate: %v", err)
	}

	// Inject mobile-specific scripts
	if err := emulator.InjectMobileSpecificScripts(); err != nil {
		log.Printf("Warning: Failed to inject mobile scripts: %v", err)
	}

	// Wait for user to close
	emulator.Wait()
}
