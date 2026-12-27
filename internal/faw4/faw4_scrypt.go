package faw4

import "math/bits"

func faw4Salsa208Opt(x *[16]uint32) {
	a, b, c, d := x[0], x[1], x[2], x[3]
	e, f, g, h := x[4], x[5], x[6], x[7]
	i, j, k, l := x[8], x[9], x[10], x[11]
	m, n, o, p := x[12], x[13], x[14], x[15]
	for r := 0; r < 4; r++ {
		// column round
		e ^= bits.RotateLeft32(a+m, 7)
		i ^= bits.RotateLeft32(e+a, 9)
		m ^= bits.RotateLeft32(i+e, 13)
		a ^= bits.RotateLeft32(m+i, 18)
		j ^= bits.RotateLeft32(f+b, 7)
		n ^= bits.RotateLeft32(j+f, 9)
		b ^= bits.RotateLeft32(n+j, 13)
		f ^= bits.RotateLeft32(b+n, 18)
		o ^= bits.RotateLeft32(k+g, 7)
		c ^= bits.RotateLeft32(o+k, 9)
		g ^= bits.RotateLeft32(c+o, 13)
		k ^= bits.RotateLeft32(g+c, 18)
		d ^= bits.RotateLeft32(p+l, 7)
		h ^= bits.RotateLeft32(d+p, 9)
		l ^= bits.RotateLeft32(h+d, 13)
		p ^= bits.RotateLeft32(l+h, 18)
		// row round
		b ^= bits.RotateLeft32(a+d, 7)
		c ^= bits.RotateLeft32(b+a, 9)
		d ^= bits.RotateLeft32(c+b, 13)
		a ^= bits.RotateLeft32(d+c, 18)
		g ^= bits.RotateLeft32(f+e, 7)
		h ^= bits.RotateLeft32(g+f, 9)
		e ^= bits.RotateLeft32(h+g, 13)
		f ^= bits.RotateLeft32(e+h, 18)
		l ^= bits.RotateLeft32(k+j, 7)
		i ^= bits.RotateLeft32(l+k, 9)
		j ^= bits.RotateLeft32(i+l, 13)
		k ^= bits.RotateLeft32(j+i, 18)
		m ^= bits.RotateLeft32(p+o, 7)
		n ^= bits.RotateLeft32(m+p, 9)
		o ^= bits.RotateLeft32(n+m, 13)
		p ^= bits.RotateLeft32(o+n, 18)
	}
	x[0], x[1], x[2], x[3] = x[0]+a, x[1]+b, x[2]+c, x[3]+d
	x[4], x[5], x[6], x[7] = x[4]+e, x[5]+f, x[6]+g, x[7]+h
	x[8], x[9], x[10], x[11] = x[8]+i, x[9]+j, x[10]+k, x[11]+l
	x[12], x[13], x[14], x[15] = x[12]+m, x[13]+n, x[14]+o, x[15]+p
}
