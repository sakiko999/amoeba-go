// profile 媒体代理薄封装：复用宿主统一的 *platform.MediaProxy，并对 ProfileTarget 头像与封面做代理包装。

package profile

import "mygo-host/platform"

// AttachMediaProxy 为个人主页服务注入共享媒体代理（不挂为 *Service 导出方法以免干扰 BindAs）。
func AttachMediaProxy(s *Service, p *platform.MediaProxy) {
	if s != nil && p != nil {
		s.imgProxy = p
	}
}

// ImageProxyOf 返回个人主页当前持有的共享媒体代理句柄，供其他服务复用。
func ImageProxyOf(s *Service) *platform.MediaProxy {
	if s == nil {
		return nil
	}
	return s.imgProxy
}

func wrapTargetMedia(p *platform.MediaProxy, t ProfileTarget) ProfileTarget {
	if p == nil {
		return t
	}
	t.Avatar = p.WrapURL(t.Avatar)
	t.LiveCover = p.WrapURL(t.LiveCover)
	return t
}
