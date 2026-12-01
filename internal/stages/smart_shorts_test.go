package stages

import (
 "math"
 "fmt"
 "os/exec"
 "path/filepath"
 "encoding/json"
 "strings"
 "testing"
)

func TestPlanSmartShorts(t *testing.T) {
 cases:=[]struct{name string;total float64;max int;scene float64;durations []float64}{
  {"fixed",125,50,0,[]float64{50,50,25}},
  {"scene aligned",125,50,30,[]float64{30,30,30,35}},
  {"short video",8,50,30,[]float64{8}},
  {"exact boundary",90,30,30,[]float64{30,30,30}},
 }
 for _,tc:=range cases {t.Run(tc.name,func(t *testing.T){
  segments,err:=PlanSmartShorts(tc.total,tc.max,tc.scene)
  if err!=nil {t.Fatal(err)}
  if len(segments)!=len(tc.durations){t.Fatalf("count=%d expected %d (%+v)",len(segments),len(tc.durations),segments)}
  elapsed:=0.0
  for i,segment:=range segments {
   if math.Abs(segment.Start-elapsed)>0.000001 {t.Fatalf("segment %d is not contiguous",i)}
   if math.Abs(segment.Duration-tc.durations[i])>0.000001 {t.Fatalf("segment %d duration=%v wanted %v",i,segment.Duration,tc.durations[i])}
   if segment.Duration>float64(tc.max)+0.000001{t.Fatalf("segment too long %v",segment.Duration)}
   elapsed+=segment.Duration
  }
  if math.Abs(elapsed-tc.total)>0.000001{t.Fatalf("duration total=%v",elapsed)}
 })}
}

func TestPlanSmartShortsRejectsInvalid(t *testing.T) {
 for _,tc:=range []struct{duration float64;max int;scene float64}{
  {0,30,0},{math.NaN(),30,0},{math.Inf(1),30,0},{10,0,0},{10,30,-1},{10,30,math.NaN()},
 } {
  if _,err:=PlanSmartShorts(tc.duration,tc.max,tc.scene);err==nil {t.Fatalf("accepted invalid %+v",tc)}
 }
}

func TestSmartCropFilter(t *testing.T) {
 for mode,want:=range map[string]string{"center":"(in_w-1080)/2","left":"crop=1080:1920:0:","right":"crop=1080:1920:in_w-1080:","pan":"zoompan="} {
  got,err:=SmartCropFilter(mode)
  if err!=nil || !strings.Contains(got,want){t.Fatalf("mode=%s got %q error=%v",mode,got,err)}
 }
 if _,err:=SmartCropFilter("face_ai");err==nil{t.Fatal("invalid crop mode accepted")}
}

func TestFitBlurDefault(t *testing.T) {
 defaultFilter, err := SmartCropFilter("")
 if err != nil { t.Fatal(err) }
 explicitFilter, err := SmartCropFilter("fit-blur")
 if err != nil || defaultFilter != explicitFilter { t.Fatalf("default differs: %v", err) }
 for _, part := range []string{"force_original_aspect_ratio=decrease", "boxblur=", "[background][foreground]overlay=", "shortest=1[v]"} {
  if !strings.Contains(defaultFilter, part) { t.Fatalf("missing %s", part) }
 }
}

func TestFitBlurMedia(t *testing.T) {
 for _, bin := range []string{"ffmpeg", "ffprobe"} {
  if _, err := exec.LookPath(bin); err != nil { t.Skipf("%s unavailable", bin) }
 }
 filter, err := SmartCropFilter("")
 if err != nil { t.Fatal(err) }
 for _, tc := range []struct{name string; w,h int}{
  {"landscape",640,360}, {"portrait",360,640}, {"square",480,480}, {"four_by_three",640,480},
 } {
  t.Run(tc.name, func(t *testing.T) {
   out := filepath.Join(t.TempDir(), "short.mp4")
   input := fmt.Sprintf("testsrc2=size=%dx%d:rate=24:duration=0.25",tc.w,tc.h)
   cmd := exec.Command("ffmpeg","-v","error","-y","-filter_complex_threads","1","-f","lavfi","-i",input,"-f","lavfi","-i","sine=duration=0.25","-filter_complex",filter,"-map","[v]","-map","1:a","-c:v","libx264","-threads","2","-pix_fmt","yuv420p","-c:a","aac",out)
   if b, err := cmd.CombinedOutput(); err != nil { t.Fatalf("render: %v: %s",err,b) }
   b, err := exec.Command("ffprobe","-v","error","-show_entries","stream=codec_type,width,height,sample_aspect_ratio:format=duration","-of","json",out).Output()
   if err != nil { t.Fatal(err) }
   var probe struct {
    Streams []struct { CodecType string `json:"codec_type"`; Width int; Height int; SAR string `json:"sample_aspect_ratio"` }
    Format struct { Duration string }
   }
   if err := json.Unmarshal(b,&probe); err != nil { t.Fatal(err) }
   if len(probe.Streams)!=2 || probe.Streams[0].CodecType!="video" || probe.Streams[0].Width!=1080 || probe.Streams[0].Height!=1920 || probe.Streams[0].SAR!="1:1" || probe.Streams[1].CodecType!="audio" || probe.Format.Duration!="0.250000" { t.Fatalf("unexpected output: %s",b) }
  })
 }
}
