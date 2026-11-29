// Package diag provides local Chinese explanations and portable reports. It
// does not send measurements to any external service.
package diag

import "fmt"

type Explanation struct {
	Title  string `json:"title"`
	Cause  string `json:"cause"`
	Advice string `json:"advice"`
}

func ExplanationFor(status string, code uint32) Explanation {
	switch code {
	case 11001:
		return Explanation{"缓冲区过小", "系统无法容纳此次回包。", "减小包大小，重新探测；如持续出现请保留日志。"}
	case 11002, 11003, 11004, 11005:
		return Explanation{"目标不可达", "本机或中间设备报告网络、主机、协议或端口不可达。", "检查网卡地址、路由、目标服务和访问控制；不可达不等于设备断电。"}
	case 11009:
		return Explanation{"数据包需要分片", "设置 DF 后，路径无法直接转发当前大小的数据包。", "减小载荷或运行 Path MTU 测试；MTU 包括 IP 与 ICMP 头部。"}
	case 11010:
		return Explanation{"请求超时", "在等待时间内没有收到相应的回包。", "检查目标是否允许 ICMP；同时比较 TCP / HTTP，避免把过滤或限速误判为断网。"}
	case 11013, 11014:
		return Explanation{"TTL 已耗尽", "探测包到达 TTL 限制；路由追踪中这是正常的中间跳响应。", "查看后续跳和终点；只有中间跳丢包而终点正常时，通常不能据此认定转发丢包。"}
	case 11015:
		return Explanation{"参数有误", "目标或系统拒绝了当前 IP 选项。", "恢复默认 TTL/TOS 和包大小，检查源地址是否属于本机。"}
	case 5:
		return Explanation{"访问受限", "系统或安全软件拒绝了此次操作。", "基础原生 ICMP 不要求管理员；检查终端防护策略、DLL 与网络权限。"}
	case 87:
		return Explanation{"无效参数", "Windows API 收到无法处理的参数组合。", "检查源 IP、地址族、TTL 和包大小，IPv6 请勿设置 DF/TOS。"}
	case 10049:
		return Explanation{"源地址不可用", "选择的地址当前不能用于本机连接，可能不属于本机或网卡已断开。", "刷新网卡信息，选择当前本机地址，或清空源 IP 让系统自动选路。"}
	case 10051:
		return Explanation{"没有可用网络路径", "本机网络栈找不到通往目标网络的可用路径。", "检查网卡连接、IP/掩码、默认网关和静态路由。"}
	case 10060:
		return Explanation{"套接字等待超时", "在系统允许的时间内没有完成连接或收到所需数据，可能存在过滤、丢包或服务繁忙。", "检查目标地址和服务端口，比较其他协议，并在合理范围内增加超时。"}
	case 10061:
		return Explanation{"服务拒绝连接", "连接请求被明确拒绝，常见原因是目标端口没有服务监听或被策略主动拒绝。", "核对端口与服务状态，检查防火墙拒绝规则；这不直接表示整台设备离线。"}
	case 10065:
		return Explanation{"目标主机不可达", "当前路由或网络设备报告无法到达目标主机。", "检查本机到网关的连通性、目标所在网段路由以及目标地址是否正确。"}
	case 11050:
		return Explanation{"系统未能完成 ICMP 请求", "Windows 返回通用 ICMP 失败，单凭此码不能确定远端是否故障。", "先用回环地址与默认参数复测，再检查源 IP、网卡连接、路由和本机安全软件。"}
	}
	switch status {
	case "success":
		return Explanation{"收到响应", "目标已对本次探测作出响应。", "结合一段时间的延迟、抖动和丢包趋势判断链路质量。"}
	case "timeout":
		return Explanation{"等待超时", "当前等待时间内没有收到响应；可能是丢包、过滤或应答限速。", "增大超时后复测，并比较 TCP / HTTP 与终点结果。"}
	case "unreachable":
		return Explanation{"无法到达目标", "当前路径或服务无法完成连接。", "检查网关、静态路由、目标服务端口与访问控制。"}
	case "ttl_expired":
		return Explanation{"经过一个路由跳", "TTL 在中间设备耗尽，设备返回了路由追踪响应。", "中间跳可能限制 ICMP 应答；请以终点与后续跳的情况一起判断。"}
	case "packet_too_big":
		return Explanation{"数据包过大", "包大小超过本机或路径允许的未分片大小。", "尝试更小载荷，使用 DF / Path MTU 缩小问题范围。"}
	case "cancelled":
		return Explanation{"已停止", "用户取消了当前任务。", "已完成的测量保留；停止中的探测最多等待当前超时结束。"}
	case "unsupported":
		return Explanation{"当前环境暂不支持", "此平台或协议未提供当前探测能力。", "Windows 使用原生 ICMP；其他平台可使用 TCP 或 HTTP。"}
	case "udp_no_reply":
		return Explanation{"UDP 未收到回包", "UDP 服务不一定对任意载荷应答；无响应不能等同于丢包或端口关闭。", "使用服务规定的请求与响应协议，结合目标端日志或抓包确认。"}
	case "http_error":
		return Explanation{"HTTP 已响应但状态异常", "HTTP 服务器可达，但返回的状态码表示请求或服务异常。", "检查 URL、认证、代理与服务日志；HTTP 错误不等于网络不通。"}
	case "dns_error":
		return Explanation{"DNS 记录未找到", "DNS 服务器已处理查询，但未找到指定名称或类型的记录。", "检查查询名称、记录类型、DNS 区域及所使用的服务器；这不等于服务器离线。"}
	default:
		return Explanation{"探测未完成", "可能存在解析错误、参数问题或本机网络异常。", "查看原始错误详情，先用回环地址和默认参数复测。"}
	}
}

// ExplanationForResult explains the application response separately from the
// probe's transport outcome. It never reclassifies an HTTP 4xx/5xx response as
// packet loss. Semantics: RFC 9110; Winsock mappings above follow Microsoft.
func ExplanationForResult(status string, code uint32, httpStatus int) Explanation {
	if httpStatus < 100 || httpStatus > 599 {
		return ExplanationFor(status, code)
	}
	e := httpExplanation(httpStatus)
	e.Title = fmt.Sprintf("HTTP %d · %s", httpStatus, e.Title)
	if status == "success" {
		e.Cause = "已收到 HTTP 响应，传输可达。" + e.Cause
	} else {
		network := ExplanationFor(status, code)
		e.Cause = "已收到 HTTP 响应。" + e.Cause + " 同时，本次探测仍报告：" + network.Cause
		e.Advice += " " + network.Advice
	}
	return e
}

func httpExplanation(code int) Explanation {
	switch code {
	case 301:
		return Explanation{"永久重定向", "服务器通知此资源已永久迁移到另一个地址。", "核对响应 Location 指向的正式 URL；本工具保留原状态，不自动跟随重定向。"}
	case 302:
		return Explanation{"临时重定向", "服务器要求本次请求改用另一个地址，常见于登录跳转或临时转发。", "核对目标 URL、登录流程和 Location；本工具不自动跟随重定向。"}
	case 304:
		return Explanation{"缓存内容未变化", "服务器认为客户端的缓存版本仍可使用，因此通常不返回新的正文。", "检查请求的缓存条件；若需要完整正文，使用不带条件缓存的请求核对。"}
	case 400:
		return Explanation{"请求格式有误", "服务器认为请求的语法、参数或格式无法处理。", "核对 URL、查询参数和服务要求，查看服务器请求日志。"}
	case 401:
		return Explanation{"需要身份认证", "目标资源要求有效的登录凭据，当前请求未满足认证要求。", "使用服务规定的认证方式核对访问权限；本探测不会自动提交账号密码。"}
	case 403:
		return Explanation{"访问被拒绝", "服务器理解了请求，但拒绝允许访问此资源。", "检查账号权限、来源 IP 白名单、反向代理和站点访问策略。"}
	case 404:
		return Explanation{"资源未找到", "服务器没有为当前 URL 提供可用资源，也可能按策略隐藏资源。", "核对路径、大小写、部署位置和反向代理转发规则。"}
	case 408:
		return Explanation{"服务器等待请求超时", "服务器在允许的时间内没有收到完整请求，这是 HTTP 应用层的超时响应。", "检查客户端到服务器的请求传输、代理超时及服务器日志；不要与本机探测超时混为一谈。"}
	case 429:
		return Explanation{"请求过于频繁", "服务器对当前请求实施了频率限制。", "增大探测间隔，检查服务限流策略，并按 Retry-After 提示等待后重试。"}
	case 500:
		return Explanation{"服务器内部异常", "服务端处理请求时发生异常，当前响应不能说明具体根因。", "检查应用日志、配置、依赖服务和最近的部署变更。"}
	case 502:
		return Explanation{"网关收到异常上游响应", "代理或网关从其上游服务获得了无效响应。", "检查反向代理日志、上游服务状态、协议和连接配置。"}
	case 503:
		return Explanation{"服务暂时不可用", "服务器暂时不能处理请求，可能正在维护、过载或缺少可用后端。", "检查服务负载、维护状态与后端健康，按 Retry-After 提示等待；这不等于链路断开。"}
	case 504:
		return Explanation{"网关等待上游超时", "代理或网关未能及时从上游获得所需响应。", "检查后端耗时、代理超时配置与网关到后端的网络；当前客户端已收到网关回应。"}
	}
	switch code / 100 {
	case 1:
		return Explanation{"处理中间响应", "服务器提供了请求处理中的临时信息。", "检查后续最终响应与服务协议；中间状态不代表业务已完成。"}
	case 2:
		return Explanation{"请求已成功处理", "服务器以成功类别状态回应了请求，具体正文与业务结果仍需核对。", "结合状态码、正文关键字与业务日志确认预期行为。"}
	case 3:
		return Explanation{"需要重定向或缓存处理", "响应要求按重定向或缓存规则继续处理。", "检查具体状态码与 Location/缓存条件；本工具不自动跟随重定向。"}
	case 4:
		return Explanation{"请求未被接受", "服务器返回客户端请求类别的错误，可能涉及地址、权限或请求约束。", "检查具体状态码、URL、认证及服务的请求要求。"}
	default:
		return Explanation{"服务端处理失败", "服务器返回服务端错误类别状态，具体原因需要结合日志判断。", "检查服务器、代理及后端依赖日志；收到此响应仍说明 HTTP 对端有回应。"}
	}
}
