class ApplicationController < ActionController::API
  class Unauthorized < StandardError; end
  class Forbidden < StandardError; end

  rescue_from Unauthorized, with: -> { render json: { error: "unauthorized" }, status: :unauthorized }
  rescue_from Forbidden, with: -> { render json: { error: "forbidden" }, status: :forbidden }
  rescue_from ActiveRecord::RecordNotFound, with: -> { render json: { error: "not_found" }, status: :not_found }
  rescue_from ActiveRecord::RecordInvalid do |e|
    render json: { error: "invalid", details: e.record.errors.full_messages }, status: :unprocessable_entity
  end

  private

  # Bearer-token authentication, the OAuth 2.0 "protected resource" half.
  def current_token
    @current_token ||= begin
      header = request.headers["Authorization"].to_s
      raise Unauthorized unless header.start_with?("Bearer ")
      token = AccessToken.authenticate(header.delete_prefix("Bearer "))
      raise Unauthorized unless token
      token
    end
  end

  def require_scope!(scope)
    raise Forbidden unless current_token.has_scope?(scope)
  end
end
