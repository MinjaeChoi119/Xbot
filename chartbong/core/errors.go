package core

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/aws/smithy-go"
)

// friendly는 AWS 오류를 쉬운 말로 바꾼다. 원래 오류는 괄호 안에 짧게 남긴다.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errSignedOut) || hasCode(err, "ExpiredToken") || hasCode(err, "ExpiredTokenException") {
		return errSignedOut
	}
	var api smithy.APIError
	if errors.As(err, &api) {
		code := api.ErrorCode()
		switch {
		case code == "InvalidClientTokenId" || code == "UnrecognizedClientException" || code == "InvalidAccessKeyId":
			return errors.New("AWS 액세스 키 ID가 맞지 않아요. 처음부터 끝까지 복사했는지 봐 주세요.")
		case strings.HasPrefix(code, "SignatureDoesNotMatch") || code == "InvalidSignatureException" || code == "IncompleteSignature":
			return errors.New("AWS 비밀 키가 맞지 않아요. 비밀 키를 다시 붙여넣어 주세요. 그래도 안 되면 컴퓨터 시계가 맞는지 봐 주세요.")
		case strings.Contains(code, "AccessDenied") || code == "UnauthorizedOperation":
			return errors.New("AWS 권한이 부족해요. AWS에 가입한 이메일(루트 사용자)로 로그인해 주세요. 키로 연결했다면 권한을 다시 복사해 정책에 붙여넣어 주세요. (" + code + ")")
		case strings.Contains(code, "Throttl") || code == "TooManyRequestsException":
			return errors.New("AWS가 잠깐 바빠요. 조금 뒤에 다시 눌러 주세요.")
		}
		return errors.New("AWS가 이렇게 답했어요: " + api.ErrorMessage() + " (" + code + ")")
	}
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New("인터넷 연결을 확인해 주세요. AWS에 닿지 않아요.")
	}
	return err
}

func hasCode(err error, code string) bool {
	var api smithy.APIError
	return errors.As(err, &api) && api.ErrorCode() == code
}
