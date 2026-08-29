class Application < ApplicationRecord
  has_many :access_tokens, dependent: :destroy
  has_many :audit_logs

  validates :name, presence: true
  validates :client_id, presence: true, uniqueness: true

  before_validation :generate_client_id, on: :create

  # Sets the plaintext secret once, at creation time, and stores only its digest.
  # The plaintext is returned to the caller exactly once and never persisted.
  def self.register!(name:)
    app = new(name: name)
    plaintext_secret = SecureRandom.hex(24)
    app.client_secret_digest = BCrypt::Password.create(plaintext_secret)
    app.save!
    [app, plaintext_secret]
  end

  def authenticate_secret(plaintext)
    BCrypt::Password.new(client_secret_digest) == plaintext
  rescue BCrypt::Errors::InvalidHash
    false
  end

  private

  def generate_client_id
    self.client_id ||= "app_#{SecureRandom.hex(10)}"
  end
end
