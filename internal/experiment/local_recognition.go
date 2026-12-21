package experiment

import (
 "context"
 "encoding/json"
 "fmt"
 "io"
 "net"
 "sync"
 "medodpi/internal/protocol/recognizer"
)

// This is an instrumented protocol-recognition endpoint, not an SSH/TLS server.
// It returns its observed bytes' digest and independently parsed classification.
func runRecognitionLocal(ctx context.Context,c Config,a advancedArtifacts)(*EndpointObservation,*EndpointObservation,error){
 listener,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{return nil,nil,err};defer listener.Close()
 var workers sync.WaitGroup;done:=make(chan struct{})
 go func(){defer close(done);for{conn,e:=listener.Accept();if e!=nil{return};workers.Add(1);go func(){defer workers.Done();defer conn.Close();_ = conn.SetDeadline(endpointDeadline(ctx));b,e:=io.ReadAll(io.LimitReader(conn,65537));if e!=nil||len(b)>65536{return};_ = json.NewEncoder(conn).Encode(map[string]any{"SHA256":hashBytes(b),"Bytes":len(b),"Analysis":recognizer.Analyze(b,"staged")})}()}}()
 defer func(){_ = listener.Close();<-done;workers.Wait()}()
 probe:=func(input []byte)*EndpointObservation {
  out:=&EndpointObservation{Address:listener.Addr().String(),Implementation:"MedoDPI controlled protocol-recognition endpoint (no SSH/TLS handshake)",WireInput:input,WireInputSHA256:hashBytes(input),Outcome:"ENDPOINT_REJECTED"}
  conn,e:=(&net.Dialer{}).DialContext(ctx,"tcp4",listener.Addr().String());if e!=nil{out.Error=e.Error();return out};defer conn.Close();_ = conn.SetDeadline(endpointDeadline(ctx))
  if _,e=conn.Write(input);e!=nil{out.Error=e.Error();return out};if tcp,ok:=conn.(*net.TCPConn);ok{_ = tcp.CloseWrite()}
  var response struct{SHA256 string;Bytes int;Analysis any};if e=json.NewDecoder(conn).Decode(&response);e!=nil{out.Error=e.Error();return out}
  out.ApplicationSucceeded=response.SHA256==hashBytes(input)&&response.Bytes==len(input);out.ProtocolAccepted=out.ApplicationSucceeded;out.MethodEvidence=response.Analysis;out.WireBytes=len(input);if out.ApplicationSucceeded{out.Outcome="RECOGNITION_ENDPOINT_OBSERVED_INPUT"};return out
 }
 if err=c.beginBaseline(ctx,listener.Addr().String(),"tcp");err!=nil{return nil,nil,err};baseline:=probe(a.Baseline)
 if err=c.beginCandidate(ctx,baseline,listener.Addr().String(),"tcp");err!=nil{return baseline,nil,err};candidate:=probe(a.Input)
 if candidate.Error!=""{candidate.Error=fmt.Sprintf("recognition endpoint: %s",candidate.Error)};return baseline,candidate,nil
}
