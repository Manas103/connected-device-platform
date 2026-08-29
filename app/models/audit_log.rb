class AuditLog < ApplicationRecord
  belongs_to :application, optional: true
  belongs_to :device, optional: true

  validates :action, presence: true

  scope :recent_first, -> { order(created_at: :desc) }
end
