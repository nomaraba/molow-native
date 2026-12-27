package player

import (
	"sync"

	"github.com/egoist/mygo/ui/shader"
)

// Default backdrop shader uniforms matching molow frontend/src/lib/backdrop-gl.ts.
const (
	DefaultBackdropIntensity  float32 = 0.25
	DefaultBackdropScale      float32 = 1.25
	DefaultBackdropSaturation float32 = 1.35
	DefaultBackdropDim        float32 = 0.85
	BackdropCrossfadeMs       float64 = 1400.0
	BackdropMaxFPS            float32 = 30.0
)

// backdropShaderSrc is a 1:1 Kage port of molow's Kawarp 4-octave 2D simplex
// noise ambient backdrop shader with dual-texture crossfade and dithering.
const backdropShaderSrc = `package main

var Time float
var Blend float
var Intensity float
var Scale float
var Saturation float
var Dim float

func mod289v3(x vec3) vec3 {
	return x - floor(x*(1.0/289.0))*289.0
}

func mod289v2(x vec2) vec2 {
	return x - floor(x*(1.0/289.0))*289.0
}

func permute(x vec3) vec3 {
	return mod289v3(((x * 34.0) + 1.0) * x)
}

func snoise(v vec2) float {
	C := vec4(0.211324865405187, 0.366025403784439, -0.577350269189626, 0.024390243902439)
	i := floor(v + dot(v, C.yy))
	x0 := v - i + dot(i, C.xx)
	var i1 vec2
	if x0.x > x0.y {
		i1 = vec2(1.0, 0.0)
	} else {
		i1 = vec2(0.0, 1.0)
	}
	x12 := x0.xyxy + C.xxzz
	x12.xy -= i1
	i = mod289v2(i)
	p := permute(permute(i.y+vec3(0.0, i1.y, 1.0)) + i.x + vec3(0.0, i1.x, 1.0))
	m := max(vec3(0.5)-vec3(dot(x0, x0), dot(x12.xy, x12.xy), dot(x12.zw, x12.zw)), vec3(0.0))
	m = m * m
	m = m * m
	x := 2.0*fract(p*C.www) - 1.0
	h := abs(x) - 0.5
	ox := floor(x + 0.5)
	a0 := x - ox
	m *= 1.79284291400159 - 0.85373472095314*(a0*a0+h*h)
	g := vec3(
		a0.x*x0.x+h.x*x0.y,
		a0.y*x12.x+h.y*x12.y,
		a0.z*x12.z+h.z*x12.w,
	)
	return 130.0 * dot(m, g)
}

func hash3(p vec3) float {
	p = fract(p * 0.1031)
	p += dot(p, p.zyx+31.32)
	return fract((p.x + p.y) * p.z)
}

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	if sz.x <= 0 || sz.y <= 0 {
		return vec4(0.075, 0.075, 0.082, 1.0)
	}
	vuv := pos / sz
	sc := Scale
	if sc <= 0.01 {
		sc = 1.25
	}
	uv := (vuv-0.5)/sc + 0.5
	t := Time * 0.05

	centerWeight := 1.0 - smoothstep(0.0, 0.7, length(uv-vec2(0.5, 0.5)))
	n1 := snoise(uv*0.35 + vec2(t, t*0.7))
	n2 := snoise(uv*0.35 + vec2(-t*0.8, t*0.5) + vec2(50.0, 50.0))
	n3 := snoise(uv*0.9 + vec2(t*1.2, -t) + vec2(100.0, 0.0))
	n4 := snoise(uv*0.9 + vec2(-t, t*1.1) + vec2(0.0, 100.0))

	warp := vec2(n1*0.65+n3*0.35, n2*0.65+n4*0.35) * centerWeight
	w := clamp(uv+warp*Intensity, vec2(0.0, 0.0), vec2(1.0, 1.0))

	sz0 := image0Size()
	sz1 := image1Size()
	var colA vec3
	var colB vec3
	if sz0.x > 0 && sz0.y > 0 {
		half := vec2(0.5, 0.5)
		p0 := clamp(w*(sz0-vec2(1.0, 1.0))+half, half, sz0-half)
		colA = image0Sample(p0).rgb
	} else {
		colA = vec3(0.11, 0.11, 0.13)
	}
	if sz1.x > 0 && sz1.y > 0 {
		half := vec2(0.5, 0.5)
		p1 := clamp(w*(sz1-vec2(1.0, 1.0))+half, half, sz1-half)
		colB = image1Sample(p1).rgb
	} else {
		colB = colA
	}

	col := mix(colB, colA, clamp(Blend, 0.0, 1.0))

	c := vuv - vec2(0.5, 0.5)
	col *= 1.0 - dot(c, c)*0.3

	gray := dot(col, vec3(0.299, 0.587, 0.114))
	col = mix(vec3(gray), col, Saturation)
	col *= Dim
	col += (hash3(vec3(floor(pos), floor(Time*30.0))) - 0.5) / 255.0 * 1.5
	col = clamp(col, vec3(0.0, 0.0, 0.0), vec3(1.0, 1.0, 1.0))
	return vec4(col, 1.0)
}
`

var (
	backdropOnce   sync.Once
	backdropShader *shader.Shader
	backdropErr    error
)

// CompileBackdropShader compiles and caches KaSaW's Kage ambient backdrop shader.
func CompileBackdropShader() (*shader.Shader, error) {
	backdropOnce.Do(func() {
		backdropShader, backdropErr = shader.Compile(backdropShaderSrc)
	})
	return backdropShader, backdropErr
}
