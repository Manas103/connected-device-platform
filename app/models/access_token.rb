class AccessToken < ApplicationRecord
  belongs_to :application

  VALID_SCOPES = %w[device:command device:read console:read].freeze
  DEFAULT_TTL_SECONDS = 3600

  validates :token_digest, presence: true, uniqueness: true
  validates :expires_at, presence: true
  validate :scopes_are_known

  # Issues a new scoped bearer token for an application. Returns [record, plaintext_token].
  # The plaintext is only ever available here, at issuance time; the database only ever
  # sees a SHA-256 digest of it, the same way a password would be hashed.
  def self.issue!(application:, scopes:, ttl_seconds: DEFAULT_TTL_SECONDS)
    plaintext = "cdp_#{SecureRandom.urlsafe_base64(32)}"
    record = create!(
      application: application,
      token_digest: digest(plaintext),
      scopes: Array(scopes).join(" "),
      expires_at: ttl_seconds.seconds.from_now
    )
    [record, plaintext]
  end

  def self.digest(plaintext)
    Digest::SHA256.hexdigest(plaintext)
  end

  def self.authenticate(plaintext)
    return nil if plaintext.blank?
    token = find_by(token_digest: digest(plaintext))
    return nil unless token&.active?
    token
  end

  def scope_list
    scopes.to_s.split(" ")
  end

  def has_scope?(name)
    scope_list.include?(name.to_s)
  end

  def active?
    revoked_at.nil? && expires_at.future?
  end

  def revoke!
    update!(revoked_at: Time.current)
  end

  private

  def scopes_are_known
    unknown = scope_list - VALID_SCOPES
    errors.add(:scopes, "contains unknown scope(s): #{unknown.join(', ')}") if unknown.any?
  end
end
