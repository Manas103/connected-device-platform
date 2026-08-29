# OAuth 2.0 client-credentials grant, scoped. A third-party application trades
# its client_id/client_secret for a short-lived bearer token carrying exactly the
# scopes it asked for and nothing more; every issuance is written to the audit log
# that the React console reads.
class TokensController < ApplicationController
  def create
    app = Application.find_by(client_id: params.require(:client_id))
    raise Unauthorized unless app&.authenticate_secret(params.require(:client_secret))

    requested_scopes = params.fetch(:scope, "").to_s.split(" ")
    unknown = requested_scopes - AccessToken::VALID_SCOPES
    return render json: { error: "invalid_scope", unknown: unknown }, status: :bad_request if unknown.any?

    token, plaintext = AccessToken.issue!(application: app, scopes: requested_scopes)
    AuditLog.create!(application: app, action: "token_issued", scope_used: token.scopes, accepted: true)

    render json: {
      access_token: plaintext,
      token_type: "bearer",
      scope: token.scopes,
      expires_in: (token.expires_at - Time.current).to_i
    }, status: :created
  end
end
