# Hardware assessment

The original Collar Pet has an Orange Pi Zero 3W, Allwinner A733, 4 GB RAM and an ESP32-S3 coprocessor. PT35 uses a Raspberry Pi 5 with 8 GB RAM and a 640×480 display. It runs the same Linux ARM64 executable. The future 6 GB collar variant uses the same dynamic measurements. The ESP32 can continue running the collar’s existing hardware services. Familiar opens no UART, GPIO, I²C or GPU device on their behalf.

| Signal | Linux / Android | Windows |
| --- | --- | --- |
| CPU | Architecture, visible cores, short throughput sample, aggregate utilisation from procfs when exposed | Architecture, cores, throughput sample, system times and processor identity |
| RAM / storage | MemAvailable, total RAM, cgroup v2 limits where exposed, filesystem free space. Android additionally supplies ActivityManager readings. | GlobalMemoryStatusEx and available disk space |
| Temperature | Readable thermal zones, optional timestamped sensor bridge | Best-effort ACPI WMI thermal-zone query; many systems do not expose a reading |
| Battery | Linux power-supply class, fresh collar sample or Android BatteryManager | GetSystemPowerStatus |
| Acceleration | Enumerate DRM/render, PowerVR, NVIDIA and accelerator device nodes. Optionally run installed Vulkan/OpenCL enumeration tools. | Best-effort CIM video controller and ComputeAccelerator inventory; NVIDIA driver probe |
| Model performance | Timed token generation from the configured running provider | Same provider and metric |

The A733 family includes a PowerVR BXM-4-64 GPU and an integrated NPU rated up to 3 TOPS. Vendor NPU examples use a VIPLite driver and compatible compiled NBG models. An enumerated GPU, a Vulkan version, or the presence of a device node establishes no model-specific inference throughput. The project ships no NPU driver, converted weights or assumed accelerator runtime. CPU behaviour is always available. [Radxa A733 hardware](https://docs.radxa.com/en/cubie/a7a) · [A733 model validation](https://docs.radxa.com/en/cubie/a7z/app-dev/npu-dev/cubie-vpm-run)

**Battery Saver**, **Balanced**, **Performance**, **Unrestricted** and **Custom** adjust activity interval, memory window, animation frequency and scheduling. Thermal, disk, memory and configured utilisation limits still apply to admission. Unknown memory or storage closes admission. Unknown battery specifically prevents a portable departure. Unknown GPU/NPU capability does not prevent CPU execution. Resource recommendations are estimates. The whole-system CPU benchmark measures a short hash workload; inference speed comes from actual model generation.

Use **status** on the real 4 GB collar while its ordinary electronics services are running. Set **ReserveRAMMiB**, **PerFamiliarMiB**, **MaxResidents**, **MaxCPUPercent**, **MinBattery**, **ReserveDiskMiB** and **MaxTempC** to reflect that workload. Memory and disk budgets are commitments enforced by the host runtime; an independently running model server has its own operating-system resource use. A low-power profile reduces background work without displacing residents.
