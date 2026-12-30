// 本文件声明 agent 包用到的消息键，各语言的文案放在 i18n/locales 下的语言文件里
// 键名按「包名.用途」命名，本包的两条角色各占一半：客户端侧键描述本地接入与透传，源站侧键描述接入校验与上游转发
// 文案保留 [<来源地址>] 这类标签，使同一条日志仍能指出它属于哪一条连接
//
// This file declares the message keys agent uses, and the copy of each language lives in the language files under i18n/locales
// A key is named package.purpose and the two roles of this package split them: the client-side keys describe local access and passthrough, while the origin-side keys describe access validation and upstream forwarding
// The text keeps tags such as [<source address>], so one log line still names the connection it belongs to
package agent

import (
	"fmt"

	"github.com/MarchSnow-1/OptiRoute/i18n"
)

const (
	// KeyClientListening 是 Client Agent 的本地监听端口就绪时的键，参数为监听地址
	// KeyClientListening is the key used once the local listener of the Client Agent is ready, whose argument is the listen address
	KeyClientListening i18n.Key = "agent.client_listening"

	// KeyAcceptFailed 是 Accept 返回错误时的键，参数为 Accept 错误
	// 该键被 Client Agent 与 Server Agent 两侧的 Accept 循环共用，两处的处理方式一致
	//
	// KeyAcceptFailed is the key used when Accept returns an error, whose argument is that error
	// The key is shared by the Accept loops of the Client Agent and the Server Agent, which handle the error the same way
	KeyAcceptFailed i18n.Key = "agent.accept_failed"

	// KeyLocalAccessRateLimited 是单个来源 IP 的本地接入超过限速时的键，参数为该来源主机
	// KeyLocalAccessRateLimited is the key used when the local access of one source IP exceeds the rate limit, whose argument is that source host
	KeyLocalAccessRateLimited i18n.Key = "agent.local_access_rate_limited"

	// KeyLocalAccessConcurrencyFull 是本地接入额度用尽时的键，不带参数
	// KeyLocalAccessConcurrencyFull is the key used when the local access slots run out, and it takes no argument
	KeyLocalAccessConcurrencyFull i18n.Key = "agent.local_access_concurrency_full"

	// KeyAccessFlowFailed 是本地连接的接入流程失败时的键，参数依次为来源地址与失败原因
	// KeyAccessFlowFailed is the key used when the access flow of a local connection fails, with the source address and the failure reason as arguments
	KeyAccessFlowFailed i18n.Key = "agent.access_flow_failed"

	// KeyRelayEstablished 是本地连接与目标 Edge 之间的透传通道建立时的键，参数为来源地址
	// KeyRelayEstablished is the key used once the passthrough channel between a local connection and the target Edge is established, whose argument is the source address
	KeyRelayEstablished i18n.Key = "agent.relay_established"

	// KeyProbeItemListReceived 是收到引导节点下发的探测项列表时的键，参数依次为来源地址与探测项条数
	// KeyProbeItemListReceived is the key used when the probe item list delivered by the bootstrap node arrives, with the source address and the item count as arguments
	KeyProbeItemListReceived i18n.Key = "agent.probe_item_list_received"

	// KeyClientListenFailed 是 Client Agent 本地监听失败时的键，参数依次为监听地址与监听错误
	// KeyClientListenFailed is the key used when the local listener of the Client Agent fails, with the listen address and the listen error as arguments
	KeyClientListenFailed i18n.Key = "agent.client_listen_failed"

	// KeyEdgeDialFailed 是 Client Agent 连接目标 Edge 业务端口失败时的键，参数为拨号错误
	// KeyEdgeDialFailed is the key used when the Client Agent fails to dial the business port of the target Edge, whose argument is the dial error
	KeyEdgeDialFailed i18n.Key = "agent.edge_dial_failed"

	// KeyFirstPacketWriteFailed 是发送 Token 首包失败时的键，参数为写入错误
	// KeyFirstPacketWriteFailed is the key used when sending the Token first packet fails, whose argument is the write error
	KeyFirstPacketWriteFailed i18n.Key = "agent.first_packet_write_failed"

	// KeyAckWaitTimeout 是等待验签确认字节超时时的键，参数为读超时错误
	// 该分支只在下层错误满足 net.Error 且 Timeout 为真时成立
	//
	// KeyAckWaitTimeout is the key used when waiting for the verification ack byte times out, whose argument is the read timeout error
	// The branch is taken only while the underlying error satisfies net.Error with Timeout reporting true
	KeyAckWaitTimeout i18n.Key = "agent.ack_wait_timeout"

	// KeyAckWaitFailed 是等待验签确认字节时连接中断的键，参数为读取错误
	// KeyAckWaitFailed is the key used when the connection drops while waiting for the verification ack byte, whose argument is the read error
	KeyAckWaitFailed i18n.Key = "agent.ack_wait_failed"

	// KeyAckByteCountAbnormal 是读到的确认字节数不是 1 时的键，参数为实际读到的字节数
	// KeyAckByteCountAbnormal is the key used when the ack byte count read is not 1, whose argument is the count actually read
	KeyAckByteCountAbnormal i18n.Key = "agent.ack_byte_count_abnormal"

	// KeyAckByteUnexpected 是确认字节取值不是 0x01 时的键，参数为该字节
	// KeyAckByteUnexpected is the key used when the ack byte holds a value other than 0x01, whose argument is that byte
	KeyAckByteUnexpected i18n.Key = "agent.ack_byte_unexpected"

	// KeyBootstrapDialFailed 是连接引导节点失败时的键，参数为拨号错误
	// KeyBootstrapDialFailed is the key used when dialling the bootstrap node fails, whose argument is the dial error
	KeyBootstrapDialFailed i18n.Key = "agent.bootstrap_dial_failed"

	// KeyMagicWriteFailed 是发送引导 Magic 失败时的键，参数为写入错误
	// KeyMagicWriteFailed is the key used when sending the bootstrap Magic fails, whose argument is the write error
	KeyMagicWriteFailed i18n.Key = "agent.magic_write_failed"

	// KeyNodeListReadFailed 是接收引导节点下发的节点列表失败时的键，参数为读取错误
	// KeyNodeListReadFailed is the key used when receiving the node list delivered by the bootstrap node fails, whose argument is the read error
	KeyNodeListReadFailed i18n.Key = "agent.node_list_read_failed"

	// KeyProbeItemListParseFailed 是探测项列表解析失败时的键，参数为解析错误
	// KeyProbeItemListParseFailed is the key used when the probe item list fails to parse, whose argument is the parse error
	KeyProbeItemListParseFailed i18n.Key = "agent.probe_item_list_parse_failed"

	// KeyProbeAllFailed 是全部探测项都失败时的键，不带参数
	// 该分支使本次接入流程直接失败，不上报任何结果
	//
	// KeyProbeAllFailed is the key used when every probe item failed, and it takes no argument
	// The branch fails the whole access flow without reporting any result
	KeyProbeAllFailed i18n.Key = "agent.probe_all_failed"

	// KeyProbeResultWriteFailed 是上报探测结果失败时的键，参数为写入错误
	// KeyProbeResultWriteFailed is the key used when reporting the probe results fails, whose argument is the write error
	KeyProbeResultWriteFailed i18n.Key = "agent.probe_result_write_failed"

	// KeyRedirectReadFailed 是接收 Redirect 命令失败时的键，参数为读取错误
	// KeyRedirectReadFailed is the key used when receiving the Redirect command fails, whose argument is the read error
	KeyRedirectReadFailed i18n.Key = "agent.redirect_read_failed"

	// KeyRedirectParseFailed 是 Redirect 命令解析失败时的键，参数为解析错误
	// KeyRedirectParseFailed is the key used when the Redirect command fails to parse, whose argument is the parse error
	KeyRedirectParseFailed i18n.Key = "agent.redirect_parse_failed"

	// KeyServerSecretLengthInvalid 是数据面密钥长度不是 requiredCommSecretLen 时的键，参数依次为要求长度与实际长度
	// 该检查在监听之前完成，使长度为零的密钥不会带着「空切片比较判定相等」的语义进入服务
	//
	// KeyServerSecretLengthInvalid is the key used when the data-plane secret is not requiredCommSecretLen bytes long, with the required length and the actual length as arguments
	// The check runs before listening, which keeps a zero-length secret out of the service, where comparing two empty slices reports equality
	KeyServerSecretLengthInvalid i18n.Key = "agent.server_secret_length_invalid"

	// KeyServerListenFailed 是 Server Agent 监听失败时的键，参数依次为监听地址与监听错误
	// KeyServerListenFailed is the key used when the listener of the Server Agent fails, with the listen address and the listen error as arguments
	KeyServerListenFailed i18n.Key = "agent.server_listen_failed"

	// KeyRedirectReceived 是收到 Redirect 命令时的键，参数依次为来源地址、目标 IP 与业务端口
	// KeyRedirectReceived is the key used when the Redirect command arrives, with the source address, the target IP and the service port as arguments
	KeyRedirectReceived i18n.Key = "agent.redirect_received"

	// KeyServerListening 是 Server Agent 的监听端口就绪时的键，参数为监听地址
	// KeyServerListening is the key used once the listener of the Server Agent is ready, whose argument is the listen address
	KeyServerListening i18n.Key = "agent.server_listening"

	// KeyServerAuthConcurrencyFull 是源站侧认证前握手额度用尽时的键，不带参数
	// KeyServerAuthConcurrencyFull is the key used when the pre-authentication handshake slots on the origin side run out, and it takes no argument
	KeyServerAuthConcurrencyFull i18n.Key = "agent.server_auth_concurrency_full"

	// KeyServerAuthRateLimited 是源站侧认证前连接超过每 IP 限速时的键，参数为来源地址
	// KeyServerAuthRateLimited is the key used when a pre-authentication connection on the origin side exceeds the per-IP rate limit, whose argument is the source address
	KeyServerAuthRateLimited   i18n.Key = "agent.server_auth_rate_limited"
	KeyServerClientRateLimited i18n.Key = "agent.server_client_rate_limited"

	// KeyCommSecretReadFailed 是读取通信密钥失败且错误不是 io.EOF 时的键，参数依次为来源地址与读取错误
	// KeyCommSecretReadFailed is the key used when reading the comm secret fails with an error other than io.EOF, with the source address and the read error as arguments
	KeyCommSecretReadFailed i18n.Key = "agent.comm_secret_read_failed"

	// KeyCommSecretAuthFailed 是通信密钥与配置不一致时的键，参数为来源地址
	// KeyCommSecretAuthFailed is the key used when the comm secret differs from the configured one, whose argument is the source address
	KeyCommSecretAuthFailed i18n.Key = "agent.comm_secret_auth_failed"

	// KeyAckWriteFailed 是回写 Server 确认帧失败时的键，参数依次为来源地址与写入错误
	// KeyAckWriteFailed is the key used when writing the Server ack frame back fails, with the source address and the write error as arguments
	KeyAckWriteFailed i18n.Key = "agent.ack_write_failed"

	// KeyPPv2HeaderReadFailed 是读取 PPv2 固定包头失败且错误不是 io.EOF 时的键，参数依次为来源地址与读取错误
	// KeyPPv2HeaderReadFailed is the key used when reading the fixed PPv2 header fails with an error other than io.EOF, with the source address and the read error as arguments
	KeyPPv2HeaderReadFailed i18n.Key = "agent.ppv2_header_read_failed"

	// KeyPPv2AddrReadFailed 是按附加地址长度补读 PPv2 地址数据失败时的键，参数依次为来源地址与读取错误
	// KeyPPv2AddrReadFailed is the key used when reading the PPv2 address data according to the extra address length fails, with the source address and the read error as arguments
	KeyPPv2AddrReadFailed i18n.Key = "agent.ppv2_addr_read_failed"

	// KeyPPv2HeaderInvalid 是 PPv2 包头未通过解析校验时的键，参数依次为来源地址与解析错误
	// KeyPPv2HeaderInvalid is the key used when the PPv2 header fails its parse check, with the source address and the parse error as arguments
	KeyPPv2HeaderInvalid i18n.Key = "agent.ppv2_header_invalid"

	// KeyClientRealAddrResolved 是 PPv2 解析出客户端真实地址时的键，参数依次为来源地址、客户端 IP 与客户端端口
	// 该键只在 Self.LogRealIP 为真时输出
	//
	// KeyClientRealAddrResolved is the key used once the PPv2 header yields the client real address, with the source address, the client IP and the client port as arguments
	// The key is logged only while Self.LogRealIP is true
	KeyClientRealAddrResolved i18n.Key = "agent.client_real_addr_resolved"

	// KeyUpstreamConnectFailed 是连接上游失败时的键，参数依次为来源地址与拨号错误
	// KeyUpstreamConnectFailed is the key used when dialling the upstream fails, with the source address and the dial error as arguments
	KeyUpstreamConnectFailed i18n.Key = "agent.upstream_connect_failed"

	// KeyPPv2UpstreamWriteFailed 是向上游写入 PPv2 包头失败时的键，参数依次为来源地址与写入错误
	// KeyPPv2UpstreamWriteFailed is the key used when writing the PPv2 header to the upstream fails, with the source address and the write error as arguments
	KeyPPv2UpstreamWriteFailed i18n.Key = "agent.ppv2_upstream_write_failed"

	// KeyPPv2Injected 是向上游注入 PPv2 包头成功时的键，参数依次为来源地址与客户端 IP
	// KeyPPv2Injected is the key used once the PPv2 header has been injected towards the upstream, with the source address and the client IP as arguments
	KeyPPv2Injected i18n.Key = "agent.ppv2_injected"

	// KeyRelayUpstreamEstablished 是源站侧转发通道建立时的键，参数依次为来源地址、客户端 IP 与上游地址
	// KeyRelayUpstreamEstablished is the key used once the forwarding channel on the origin side is established, with the source address, the client IP and the upstream address as arguments
	KeyRelayUpstreamEstablished              i18n.Key = "agent.relay_upstream_established"
	KeyPPv2InjectedWithoutRealIP             i18n.Key = "agent.ppv2_injected_without_real_ip"
	KeyRelayUpstreamEstablishedWithoutRealIP i18n.Key = "agent.relay_upstream_established_without_real_ip"
)

// errf 按消息键取当前语言的格式串并交给 fmt.Errorf
// 取的是未填充的格式串而不是已渲染的文本，使 %w 仍由 fmt.Errorf 处理，错误链得以保留
// 这些错误会被 agent 的调用方经 %w 嵌入日志行，因此文案同样取自目录
//
// errf takes the format string of a message key in the current language and hands it to fmt.Errorf
// The unfilled format string is used rather than rendered text, so a %w verb is still handled by fmt.Errorf and the error chain survives
// A caller of agent embeds these errors in a log line through %w, so their text comes from the catalogue as well
func errf(key i18n.Key, args ...any) error {
	return fmt.Errorf(i18n.T(key), args...)
}
