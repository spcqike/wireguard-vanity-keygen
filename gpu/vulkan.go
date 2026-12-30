// Package gpu runs the same X25519 public key shader as the local WebGPU client.
// It only accepts fresh private scalars supplied by the generator.
package gpu

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
)

//go:generate node generate.cjs
//go:embed public.wgsl
var shaderCode string

type Info struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Driver string `json:"driver"`
	Vendor uint32 `json:"vendor_id"`
	Device uint32 `json:"device_id"`
}

type Backend struct {
	Info                   Info
	Count                  int
	dev                    *wgpu.Device
	input, output, staging *wgpu.Buffer
	group                  *wgpu.BindGroup
	pipeline               *wgpu.ComputePipeline
	release                []func()
}

func (b *Backend) Close() {
	if b.dev != nil {
		b.dev.Poll(wgpu.PollWait)
	}
	for i := len(b.release) - 1; i >= 0; i-- {
		b.release[i]()
	}
	b.release = nil
	b.dev = nil
}

func enumerate() (*wgpu.Instance, []*wgpu.Adapter, error) {
	if err := loadVulkan(); err != nil {
		return nil, nil, err
	}
	inst, err := wgpu.CreateInstance(&wgpu.InstanceDescriptor{Backends: wgpu.BackendsVulkan})
	if err != nil {
		return nil, nil, fmt.Errorf("Vulkan: %w", err)
	}
	adapters := inst.EnumerateAdapters()
	if len(adapters) == 0 {
		inst.Release()
		return nil, nil, errors.New("no Vulkan adapter available, check your graphics driver")
	}
	return inst, adapters, nil
}

func describe(i int, a *wgpu.Adapter) Info {
	d := a.Info()
	return Info{i, d.Name, d.DeviceType.String(), d.Driver, d.VendorID, d.DeviceID}
}

func List() ([]Info, error) {
	inst, adapters, err := enumerate()
	if err != nil {
		return nil, err
	}
	defer inst.Release()
	var out []Info
	for i, a := range adapters {
		out = append(out, describe(i, a))
		a.Release()
	}
	return out, nil
}

// Open selects the integrated adapter by default. Software devices require
// an explicit index so they cannot silently skew automatic measurements.
func Open(index, count int) (*Backend, error) {
	if count < 64 || count > 4096 || count%64 != 0 {
		return nil, errors.New("batch must be a multiple of 64 in 64..4096")
	}
	inst, adapters, err := enumerate()
	if err != nil {
		return nil, err
	}
	b := &Backend{Count: count, release: []func(){inst.Release}}
	ok := false
	defer func() {
		if !ok {
			b.Close()
		}
	}()
	for _, a := range adapters {
		b.release = append(b.release, a.Release)
	}
	if index == -1 {
		for i, a := range adapters {
			kind := a.Info().DeviceType
			if kind == gputypes.DeviceTypeIntegratedGPU {
				index = i
				break
			}
			if kind == gputypes.DeviceTypeDiscreteGPU && index < 0 {
				index = i
			}
		}
	}
	if index < 0 || index >= len(adapters) {
		return nil, errors.New("no matching hardware GPU, use --list-gpus and --gpu-index")
	}
	a := adapters[index]
	b.Info = describe(index, a)
	dev, err := a.RequestDevice(nil)
	if err != nil {
		return nil, fmt.Errorf("Vulkan device: %w", err)
	}
	b.dev = dev
	b.release = append(b.release, dev.Release)
	if err := b.configure(); err != nil {
		return nil, err
	}
	ok = true
	return b, nil
}

func (b *Backend) configure() error {
	dev := b.dev
	size := uint64(b.Count * 32)
	var err error
	for _, buf := range []struct {
		ptr   **wgpu.Buffer
		usage gputypes.BufferUsage
	}{
		{&b.input, wgpu.BufferUsageStorage | wgpu.BufferUsageCopyDst},
		{&b.output, wgpu.BufferUsageStorage | wgpu.BufferUsageCopySrc},
		{&b.staging, wgpu.BufferUsageMapRead | wgpu.BufferUsageCopyDst},
	} {
		*buf.ptr, err = dev.CreateBuffer(&wgpu.BufferDescriptor{Size: size, Usage: buf.usage})
		if err != nil {
			return err
		}
		b.release = append(b.release, (*buf.ptr).Release)
	}
	shader, err := dev.CreateShaderModule(&wgpu.ShaderModuleDescriptor{Label: "WireGuard public key", WGSL: shaderCode})
	if err != nil {
		return fmt.Errorf("shader: %w", err)
	}
	b.release = append(b.release, shader.Release)
	layout, err := dev.CreateBindGroupLayout(&wgpu.BindGroupLayoutDescriptor{Entries: []gputypes.BindGroupLayoutEntry{
		{Binding: 0, Visibility: wgpu.ShaderStageCompute, Buffer: &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeReadOnlyStorage}},
		{Binding: 1, Visibility: wgpu.ShaderStageCompute, Buffer: &gputypes.BufferBindingLayout{Type: gputypes.BufferBindingTypeStorage}},
	}})
	if err != nil {
		return err
	}
	b.release = append(b.release, layout.Release)
	b.group, err = dev.CreateBindGroup(&wgpu.BindGroupDescriptor{Layout: layout, Entries: []wgpu.BindGroupEntry{
		{Binding: 0, Buffer: b.input, Size: size}, {Binding: 1, Buffer: b.output, Size: size},
	}})
	if err != nil {
		return err
	}
	b.release = append(b.release, b.group.Release)
	pl, err := dev.CreatePipelineLayout(&wgpu.PipelineLayoutDescriptor{BindGroupLayouts: []*wgpu.BindGroupLayout{layout}})
	if err != nil {
		return err
	}
	b.release = append(b.release, pl.Release)
	b.pipeline, err = dev.CreateComputePipeline(&wgpu.ComputePipelineDescriptor{Layout: pl, Module: shader, EntryPoint: "generate"})
	if err != nil {
		return fmt.Errorf("Vulkan pipeline: %w", err)
	}
	b.release = append(b.release, b.pipeline.Release)
	return nil
}

// Public computes one batch synchronously. The caller owns both byte slices.
func (b *Backend) Public(keys, out []byte) error {
	if len(keys) != b.Count*32 || len(out) != len(keys) {
		return errors.New("GPU buffer size mismatch")
	}
	size := uint64(len(keys))
	q := b.dev.Queue()
	if err := q.WriteBuffer(b.input, 0, keys); err != nil {
		return err
	}
	enc, err := b.dev.CreateCommandEncoder(nil)
	if err != nil {
		return err
	}
	pass, err := enc.BeginComputePass(nil)
	if err != nil {
		return err
	}
	pass.SetPipeline(b.pipeline)
	pass.SetBindGroup(0, b.group, nil)
	pass.Dispatch(uint32(b.Count/64), 1, 1)
	if err = pass.End(); err != nil {
		return err
	}
	enc.ClearBuffer(b.input, 0, size)
	enc.CopyBufferToBuffer(b.output, 0, b.staging, 0, size)
	cmd, err := enc.Finish()
	if err != nil {
		return err
	}
	defer cmd.Release()
	if _, err = q.Submit(cmd); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = b.staging.Map(ctx, wgpu.MapModeRead, 0, size); err != nil {
		b.dev.Poll(wgpu.PollWait)
		return err
	}
	r, err := b.staging.MappedRange(0, size)
	if err == nil {
		copy(out, r.Bytes())
	}
	return errors.Join(err, b.staging.Unmap())
}

func (b *Backend) BatchSize() int { return b.Count }
