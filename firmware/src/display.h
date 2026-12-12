// LilyGO TTGO T-Display: ST7789 135x240 on VSPI, backlight on GPIO 4.
#pragma once

#include <LovyanGFX.hpp>

class Display : public lgfx::LGFX_Device {
  lgfx::Panel_ST7789 panel_;
  lgfx::Bus_SPI bus_;
  lgfx::Light_PWM light_;

 public:
  Display() {
    auto bus = bus_.config();
    bus.spi_host = VSPI_HOST;
    bus.freq_write = 40000000;
    bus.pin_sclk = 18;
    bus.pin_mosi = 19;
    bus.pin_miso = -1;
    bus.pin_dc = 16;
    bus_.config(bus);
    panel_.setBus(&bus_);

    auto panel = panel_.config();
    panel.pin_cs = 5;
    panel.pin_rst = 23;
    panel.panel_width = 135;
    panel.panel_height = 240;
    panel.offset_x = 52;
    panel.offset_y = 40;
    panel.invert = true;
    panel.readable = false;
    panel.bus_shared = false;
    panel_.config(panel);

    auto light = light_.config();
    light.pin_bl = 4;
    light.freq = 12000;
    light.pwm_channel = 7;
    light_.config(light);
    panel_.setLight(&light_);
    setPanel(&panel_);
  }
};
