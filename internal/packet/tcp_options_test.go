package packet

import "testing"

func TestTCPOptionBoundsAndKnownLengths(t *testing.T){
 for _,b:=range [][]byte{{2},{2,0},{2,4,1},{8,3,0},{34,3,1},{0,1},{2,4,5,180,2,4,5,180}} {_,errors:=ParseTCPOptions(b,20);if len(errors)==0 {t.Fatal("bad option accepted",b)}}
 for _,b:=range [][]byte{{1,1,2,4,5,180},{34,2},{34,6,1,2,3,4},{8,10,0,0,0,1,0,0,0,2}} {o,e:=ParseTCPOptions(b,20);if len(e)>0||len(o)==0 {t.Fatal("valid option rejected",b,e)}}
}
func FuzzTCPOptionBoundaries(f *testing.F){
 f.Add([]byte{8,10,0,0,0,1,0,0,0,2});f.Add([]byte{2,0})
 f.Fuzz(func(t *testing.T,b []byte){if len(b)>40{return};_,_=ParseTCPOptions(b,20)})
}
