package experiment

import (
 "context"
 "crypto/tls"
 "fmt"
 "io"
 "net"
 "runtime"
 "sync"
 "time"
 "medodpi/internal/protocol/quicengine"
 quic "github.com/quic-go/quic-go"
)

type liveInitialConn struct {
 net.PacketConn
 mu sync.Mutex
 config Config
 changed []byte
 mutationErr error
 attempted bool
 serverReceived int
}
func (c *liveInitialConn) WriteTo(b []byte, address net.Addr) (int,error) {
 c.mu.Lock();defer c.mu.Unlock()
 output:=b
 if !c.attempted && len(b)>5 && b[0]&0xf0==0xc0 {
  c.attempted=true
  var err error;output,err=quicengine.MutateClientInitial(b,c.config.Method,c.config.Variant)
  if err!=nil {c.mutationErr=err;return 0,err}
  c.changed=append([]byte(nil),output...)
 }
 n,err:=c.PacketConn.WriteTo(output,address);if err==nil && n==len(output){return len(b),nil};return 0,err
}

func runQUICCaseLocal(ctx context.Context,c Config) (*EndpointObservation,*EndpointObservation,error) {
 cert,roots,err:=disposableCertificate();if err!=nil{return nil,nil,err}
 socket,err:=net.ListenPacket("udp4","127.0.0.1:0");if err!=nil{return nil,nil,err};defer socket.Close()
 transport:=&quic.Transport{Conn:socket};defer transport.Close()
 listener,err:=transport.Listen(&tls.Config{Certificates:[]tls.Certificate{cert},MinVersion:tls.VersionTLS13,NextProtos:[]string{"medodpi-conformance"}},localQUICConfig());if err!=nil{return nil,nil,err};defer listener.Close()
 serverCtx,cancel:=context.WithCancel(ctx);defer cancel()
 var workers sync.WaitGroup;done:=make(chan struct{})
 go func(){defer close(done);for {peer,e:=listener.Accept(serverCtx);if e!=nil{return};workers.Add(1);go func(){defer workers.Done();defer peer.CloseWithError(0,"");stream,e:=peer.AcceptStream(serverCtx);if e!=nil{return};_ = stream.SetDeadline(endpointDeadline(serverCtx));request:=make([]byte,len(localRequest));if _,e=io.ReadFull(stream,request);e==nil&&string(request)==localRequest {_,_=io.WriteString(stream,localResponse);<-peer.Context().Done()}}()}}()
 defer func(){cancel();_ = listener.Close();<-done;workers.Wait()}()
 probe:=func(candidate bool)*EndpointObservation {
  started:=time.Now();out:=&EndpointObservation{Address:listener.Addr().String(),Implementation:"quic-go controlled QUICv1/TLS1.3 endpoint",Version:runtime.Version(),Outcome:"ENDPOINT_REJECTED",ExpectedResponseSHA256:hashBytes([]byte(localResponse))}
  defer func(){out.DurationMS=float64(time.Since(started).Microseconds())/1000}()
  clientSocket,e:=net.ListenPacket("udp4","127.0.0.1:0");if e!=nil{out.Error=e.Error();return out};defer clientSocket.Close()
  mutated:=&liveInitialConn{PacketConn:clientSocket,config:c}
  var packetConn net.PacketConn=clientSocket;if candidate {packetConn=mutated}
  client:=&quic.Transport{Conn:packetConn};defer client.Close()
  trialCtx,stop:=context.WithTimeout(ctx,2*time.Second);defer stop()
  conn,e:=client.Dial(trialCtx,listener.Addr(),&tls.Config{RootCAs:roots,ServerName:"example.test",MinVersion:tls.VersionTLS13,NextProtos:[]string{"medodpi-conformance"}},localQUICConfig())
  defer func(){mutated.mu.Lock();defer mutated.mu.Unlock();out.WireInput=append([]byte(nil),mutated.changed...);out.WireInputSHA256=hashBytes(out.WireInput);out.WireBytes=len(out.WireInput);out.MethodEvidence=map[string]any{"MutationDerivedFromLiveInitial":len(out.WireInput)>0,"MutationError":fmt.Sprint(mutated.mutationErr),"ProtocolConformanceOnly":true,"HandshakeCompleted":out.HandshakeComplete}}()
  if e!=nil{out.Error=e.Error();return out};defer conn.CloseWithError(0,"");out.HandshakeComplete=true;out.ProtocolAccepted=true
  stream,e:=conn.OpenStreamSync(trialCtx);if e!=nil{out.Error=e.Error();return out};_ = stream.SetDeadline(endpointDeadline(trialCtx))
  if _,e=io.WriteString(stream,localRequest);e!=nil{out.Error=e.Error();return out}
  response:=make([]byte,len(localResponse));_,e=io.ReadFull(stream,response);if e!=nil{out.Error=e.Error();return out};out.WireResponse=response;out.ResponseSHA256=hashBytes(response);out.ApplicationSucceeded=string(response)==localResponse;if out.ApplicationSucceeded{out.Outcome="APPLICATION_REQUEST_SUCCEEDED"};return out
 }
 address:=listener.Addr().String()
 if err=c.beginBaseline(ctx,address,"udp");err!=nil{return nil,nil,err};baseline:=probe(false)
 if err=c.beginCandidate(ctx,baseline,address,"udp");err!=nil{return baseline,nil,err}
 return baseline,probe(true),nil
}
