import{D as e,E as t,Fi as n,Gr as r,Mr as i,Q as a,Ri as o,Si as s,Ur as c,Wr as l,Xr as u,Yr as d,Z as f,_r as p,ci as m,cr as h,hi as g,ir as _,it as v,ki as y,li as b,or as x,ot as S,ui as C,wi as w,xi as T,zi as E}from"./index-HOFDUywj.js";import{t as D}from"./preview-bS4nyiUH.js";import{t as O}from"./tools-ciujgDHi.js";import{t as k}from"./VAlert-CDf4vZGK.js";import{t as A}from"./VRow-BU1Kr0WP.js";import{t as j}from"./VSelect-B7LxuPAz.js";import{t as M}from"./VTextField-D_zI4hI_.js";var N={class:`card-header`},P=t({__name:`token`,setup(t){let{t:P}=i(),F=_(),I=c(()=>e(F.theme)),L=c(()=>p(F.language)),R=y({expiration:void 0}),z=[{title:P(`tools.token.select.day`),value:24},{title:P(`tools.token.select.week`),value:168},{title:P(`tools.token.select.month`),value:720},{title:P(`tools.token.select.year`),value:8760},{title:P(`tools.token.select.permanent`),value:0}];y(!1);let B=y(``),V=()=>{R.value.expiration===void 0?x(P(`tools.token.noSelected`),`error`):O.token.post(R.value).then(e=>{B.value=e.data,R.value.expiration=void 0,x(e.message,`success`)})},H=y(`\`\`\`python [id:Python]
# pip install dmp-sdk-python (安装python-sdk)
from dmp_sdk_python import DMPClient

# 初始化客户端（通过 token 认证）
client = DMPClient("http://your-server:80", "your-token")


# 链式调用: client.模块.方法()
users = client.user.list_users()
print(users.rows)

rooms = client.room.list()
print(rooms.rows)

room_info = client.rm.get(room_id=8)
print(room_info)

mods = client.mod.get_enabled(roomID=8, worldID=24)
print(mods)

sys_info = client.pt.os_info()
print(sys_info)

cpu_usage = client.dashboard.get_sys_info()['cpu']
print(cpu_usage)
\`\`\``),U=y(`\`\`\`golang [id:Golang]
package main

import (
  "fmt"
  "net/http"
  "io"
)

func main() {
  token := "your token"
  url := "http://{ip}:{port}"
  method := "GET"
  //中文
  lang := "zh"
  //English
  //lang := "en"

  client := &http.Client{}
  req, err := http.NewRequest(method, url, nil)

  if err != nil {
    fmt.Println(err)
    return
  }
  req.Header.Add("X-DMP-TOKEN", token)
  req.Header.Add("X-I18n-Lang", lang)

  res, err := client.Do(req)
  if err != nil {
    fmt.Println(err)
    return
  }
  defer res.Body.Close()

  body, err := io.ReadAll(res.Body)
  if err != nil {
    fmt.Println(err)
    return
  }
  fmt.Println(string(body))
}
\`\`\``),W=y(`\`\`\`java [id:Java]
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;

public class Main {
    public static void main(String[] args) {
        try {
            // 定义请求的 URL
            String url = "http://{ip}:{port}";
            // 定义 token 和语言
            String token = "your token";
            String lang = "zh"; // 中文
            // String lang = "en"; // English

            // 创建 URL 对象
            URL apiUrl = new URL(url);
            // 打开连接
            HttpURLConnection connection = (HttpURLConnection) apiUrl.openConnection();
            // 设置请求方法
            connection.setRequestMethod("GET");
            // 添加请求头
            connection.setRequestProperty("X-DMP-TOKEN", token);
            connection.setRequestProperty("X-I18n-Lang", lang);

            // 获取响应码
            int responseCode = connection.getResponseCode();
            System.out.println("Response Code: " + responseCode);

            // 读取响应内容
            BufferedReader in = new BufferedReader(new InputStreamReader(connection.getInputStream()));
            String inputLine;
            StringBuilder response = new StringBuilder();

            while ((inputLine = in.readLine()) != null) {
                response.append(inputLine);
            }
            in.close();

            // 打印响应内容
            System.out.println("Response Body: " + response.toString());
        } catch (Exception e) {
            e.printStackTrace();
        }
    }
}
\`\`\``),G=y("```bash [id:cURL]\ncurl --location --globoff 'http://{ip}:{port}' \\\n--header 'X-DMP-TOKEN: token' \\\n--header 'X-I18n-Lang: lang'\n```"),K=y(`\`\`\`powershell [id:PowerShell]
$headers = New-Object "System.Collections.Generic.Dictionary[[String],[String]]"
$headers.Add("X-DMP-TOKEN", "token")
$headers.Add("X-I18n-Lang", "lang")

$response = Invoke-RestMethod 'http://{ip}:{port}' -Method 'GET' -Headers $headers
$response | ConvertTo-JSON
\`\`\``),q=H.value+`

`+U.value+`

`+W.value+`

`+G.value+`

`+K.value,J=y(window.innerHeight),Y=h(()=>{J.value=window.innerHeight},200),X=()=>Math.max(2,Math.floor(J.value-150));return m(async()=>{window.addEventListener(`resize`,Y)}),b(()=>{window.removeEventListener(`resize`,Y)}),(e,t)=>{let i=g(`copy`);return C(),r(f,{height:X()},{default:T(()=>[u(v,null,{default:T(()=>[l(`div`,N,[l(`span`,null,E(n(P)(`tools.token.title`)),1)])]),_:1}),u(a,{class:`mx-2`},{default:T(()=>[u(A,{class:`mt-4`},{default:T(()=>[u(k,{color:`warning`,density:`compact`},{default:T(()=>[d(E(n(P)(`tools.token.tip`)),1)]),_:1})]),_:1}),n(B)===``?(C(),r(A,{key:0,class:`mt-8 d-flex align-center`},{default:T(()=>[u(j,{modelValue:n(R).expiration,"onUpdate:modelValue":t[0]||=e=>n(R).expiration=e,label:n(P)(`tools.token.select.label`),items:z},null,8,[`modelValue`,`label`]),u(S,{size:`large`,class:`ml-4`,onClick:V},{default:T(()=>[d(E(n(P)(`tools.token.create`)),1)]),_:1})]),_:1})):(C(),r(A,{key:1,class:`mt-8`},{default:T(()=>[u(M,{modelValue:n(B),"onUpdate:modelValue":t[1]||=e=>w(B)?B.value=e:null,placeholder:n(P)(`placeholders.tools.token`)},{"append-inner":T(()=>[s(u(S,{variant:`text`,icon:`ri-file-copy-line`},null,512),[[i,n(B)]])]),_:1},8,[`modelValue`,`placeholder`])]),_:1})),u(A,{class:`mt-8`},{default:T(()=>[u(n(D),{"model-value":q,theme:n(I),language:n(L),"preview-theme":`github`,class:`mdp`,style:o({"overflow-y":`auto`,height:X()-220+`px`})},null,8,[`theme`,`language`,`style`])]),_:1})]),_:1})]),_:1},8,[`height`])}}},[[`__scopeId`,`data-v-f38718e3`]]);export{P as default};